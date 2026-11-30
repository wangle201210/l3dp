// This file verifies job wiring, independent recovery after a consumer failure, and the Shanghai weekly cutoff boundary.

package cron

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/service/finance"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// testRegistrar captures native job handlers without introducing another scheduling implementation.
type testRegistrar struct {
	pluginhost.JobsRegistrar
	handlers map[string]pluginhost.JobHandler
}

func (j testRegistrar) AddWithMetadata(_ context.Context, pattern, name, _, _ string, handler pluginhost.JobHandler) error {
	if pattern != "# */1 * * * *" || j.handlers[name] != nil {
		return gerror.New("invalid or duplicate native job registration")
	}
	j.handlers[name] = handler
	return nil
}

// testModels records a model batch and intentionally fails so other independent recovery can still run.
type testModels struct {
	modeling.Service
	run func(int) error
}

func (s testModels) ProcessPending(_ context.Context, n int) error { return s.run(n) }

// testPayments records the payment consumer's actual configured batch.
type testPayments struct {
	payment.Service
	run func(int) error
}

func (s testPayments) ProcessPending(_ context.Context, n int) error { return s.run(n) }

// testShipments records the shipment consumer's actual configured batch.
type testShipments struct {
	logistics.Service
	run func(int) error
}

func (s testShipments) ProcessPending(_ context.Context, n int) error { return s.run(n) }

// TestRecoveryRegistration proves consumer failures reach host logs without starving the next independent business consumer.
func TestRecoveryRegistration(t *testing.T) {
	var batches []int
	failure := gerror.New("model provider unavailable")
	jobs := testRegistrar{handlers: make(map[string]pluginhost.JobHandler)}
	svc, err := New(jobs,
		testModels{run: func(n int) error { batches = append(batches, n); return failure }},
		testPayments{run: func(n int) error { batches = append(batches, n); return nil }},
		testShipments{run: func(n int) error { batches = append(batches, n); return nil }},
		struct{ finance.Service }{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(jobs.handlers) != 2 || jobs.handlers["l3dp-weekly-settlement"] == nil || jobs.handlers["l3dp-recovery"] == nil {
		t.Fatal("native scheduler jobs were not registered")
	}
	err = jobs.handlers["l3dp-recovery"](t.Context())
	if !errors.Is(err, failure) || !slices.Equal(batches, []int{20, 50, 50}) {
		t.Fatalf("independent consumers lost their bounds, order or failure: %v %v", batches, err)
	}
}

// TestSettlementShanghaiBoundary checks UTC callers and the full midnight minute without depending on the test machine's zone.
func TestSettlementShanghaiBoundary(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	svc := serviceImpl{zone: zone}
	for _, input := range []struct {
		utc  string
		want bool
	}{
		{"2026-11-29T15:59:59Z", false},
		{"2026-11-29T16:00:00Z", true},
		{"2026-11-29T16:00:59Z", true},
		{"2026-11-29T16:01:00Z", false},
		{"2026-11-30T16:00:00Z", false},
	} {
		instant, err := time.Parse(time.RFC3339, input.utc)
		if err != nil {
			t.Fatal(err)
		}
		if got := svc.settlementDue(instant); got != input.want {
			t.Fatalf("UTC %s due=%v, want=%v", input.utc, got, input.want)
		}
	}
}
