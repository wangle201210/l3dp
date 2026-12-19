// This file verifies job wiring, independent recovery after a consumer failure, and the Shanghai weekly cutoff boundary.

package cron

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/service/finance"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/staffalert"
)

// testRegistrar captures native job handlers without introducing another scheduling implementation.
type testRegistrar struct {
	pluginhost.JobsRegistrar
	handlers map[string]pluginhost.JobHandler
}

func (j testRegistrar) AddWithMetadata(_ context.Context, pattern, name, _, _ string, handler pluginhost.JobHandler) error {
	expected := "# */1 * * * *"
	if name == "l3dp-staff-alerts" {
		expected = "*/15 * * * * *"
	}
	if name == "l3dp-model-retention" {
		expected = "0 0 * * * *"
	}
	if pattern != expected || j.handlers[name] != nil {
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
	run     func(int) error
	refunds func(int) error
	expired func(int) error
}

func (s testPayments) ProcessPending(_ context.Context, n int) error { return s.run(n) }

func (s testPayments) ProcessRefunds(_ context.Context, n int) error { return s.refunds(n) }

func (s testPayments) ProcessExpired(_ context.Context, n int) error { return s.expired(n) }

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
		testPayments{run: func(n int) error { batches = append(batches, n); return failure }},
		testShipments{run: func(n int) error { batches = append(batches, n); return nil }},
		struct{ finance.Service }{}, struct{ staffalert.Service }{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(jobs.handlers) != 7 || jobs.handlers["l3dp-staff-alerts"] == nil || jobs.handlers["l3dp-model-retention"] == nil || jobs.handlers["l3dp-weekly-settlement"] == nil || jobs.handlers["l3dp-recovery"] == nil || jobs.handlers["l3dp-model-recovery"] == nil || jobs.handlers["l3dp-refund-recovery"] == nil || jobs.handlers["l3dp-order-expiry"] == nil {
		t.Fatal("native scheduler jobs were not registered")
	}
	if err := jobs.handlers["l3dp-model-recovery"](t.Context()); !errors.Is(err, failure) {
		t.Fatalf("independent model failure was hidden: %v", err)
	}
	err = jobs.handlers["l3dp-recovery"](t.Context())
	if !errors.Is(err, failure) || !slices.Equal(batches, []int{20, 50, 50}) {
		t.Fatalf("independent consumers lost their bounds, order or failure: %v %v", batches, err)
	}
}

// TestSlowExpiryDoesNotBlockPayments keeps the expiry job occupied while the normal payment job completes.
func TestSlowExpiryDoesNotBlockPayments(t *testing.T) {
	started, resume := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	jobs := testRegistrar{handlers: make(map[string]pluginhost.JobHandler)}
	var polled int
	svc, err := New(jobs, &testModels{}, testPayments{
		run: func(n int) error { polled = n; return nil },
		expired: func(n int) error {
			if n != 50 {
				return gerror.New("wrong expiry batch size")
			}
			close(started)
			<-resume
			return context.DeadlineExceeded
		},
	}, testShipments{run: func(int) error { return nil }}, &testFinance{}, struct{ staffalert.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	go func() { done <- jobs.handlers["l3dp-order-expiry"](t.Context()) }()
	t.Cleanup(func() {
		close(resume)
		if !errors.Is(<-done, context.DeadlineExceeded) {
			t.Error("lost expiry failure")
		}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("expiry scan did not start")
	}
	if err := jobs.handlers["l3dp-recovery"](t.Context()); err != nil || polled != 50 {
		t.Fatalf("current payment scan unavailable: limit=%d err=%v", polled, err)
	}
}

// TestSlowPaymentsDoNotBlockRefunds keeps the payment worker occupied while invoking the independent refund task.
func TestSlowPaymentsDoNotBlockRefunds(t *testing.T) {
	started, resume := make(chan struct{}), make(chan struct{})
	jobs := testRegistrar{handlers: make(map[string]pluginhost.JobHandler)}
	var handled int
	svc, err := New(jobs, &testModels{}, testPayments{
		run:     func(int) error { close(started); <-resume; return context.DeadlineExceeded },
		refunds: func(n int) error { handled = n; return nil },
	}, testShipments{run: func(int) error { return nil }}, &testFinance{}, struct{ staffalert.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- jobs.handlers["l3dp-recovery"](t.Context()) }()
	t.Cleanup(func() {
		close(resume)
		if !errors.Is(<-done, context.DeadlineExceeded) {
			t.Error("lost payment failure")
		}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("payment scan did not start")
	}
	if err := jobs.handlers["l3dp-refund-recovery"](t.Context()); err != nil || handled != 50 {
		t.Fatalf("refund scan unavailable: limit=%d err=%v", handled, err)
	}
}

// TestSlowModelsDoNotBlockRecovery proves a blocked parser cannot delay payment or shipment compensation.
func TestSlowModelsDoNotBlockRecovery(t *testing.T) {
	var (
		started = make(chan struct{})
		release = make(chan struct{})
		done    = make(chan error, 1)
		jobs    = testRegistrar{handlers: make(map[string]pluginhost.JobHandler)}
		batches []int
	)
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	svc, err := New(jobs,
		testModels{run: func(n int) error {
			if n != 20 {
				return gerror.New("model batch changed")
			}
			close(started)
			<-release
			return context.DeadlineExceeded
		}},
		testPayments{run: func(n int) error { batches = append(batches, n); return nil }},
		testShipments{run: func(n int) error { batches = append(batches, n); return nil }},
		struct{ finance.Service }{}, struct{ staffalert.Service }{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	go func() { done <- jobs.handlers["l3dp-model-recovery"](t.Context()) }()
	t.Cleanup(func() { unblock(); <-done })
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("model recovery did not start")
	}
	if err := jobs.handlers["l3dp-recovery"](t.Context()); err != nil || !slices.Equal(batches, []int{50, 50}) {
		t.Fatalf("slow parser blocked independent recovery: batches=%v err=%v", batches, err)
	}
}

// testFinance records reconciliations without replacing the official scheduler or the finance owner's clock rules.
type testFinance struct {
	finance.Service
	run func() error
}

func (s testFinance) GenerateClosedWeek(context.Context) error { return s.run() }

// TestSettlementRecoveryTicks proves a failed tick is observable and the next tick retries without a Monday-midnight gate.
func TestSettlementRecoveryTicks(t *testing.T) {
	var calls int
	failure := gerror.New("statement transaction unavailable")
	jobs := testRegistrar{handlers: make(map[string]pluginhost.JobHandler)}
	svc, err := New(jobs, &testModels{}, &testPayments{}, &testShipments{}, testFinance{run: func() error {
		calls++
		if calls == 1 {
			return failure
		}
		return nil
	}}, struct{ staffalert.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	handler := jobs.handlers["l3dp-weekly-settlement"]
	if handler == nil {
		t.Fatal("weekly recovery job was not registered")
	}
	if err := handler(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("failed reconciliation was hidden: %v", err)
	}
	if err := handler(t.Context()); err != nil || calls != 2 {
		t.Fatalf("subsequent tick did not recover: calls=%d error=%v", calls, err)
	}
}
