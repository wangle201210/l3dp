// This file verifies one-document versioned persistence, permissions and exact fee calculations without a private configuration store.

package pricing

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// policyAccess supplies only the authorization contract consumed by this isolated policy test.
// Real business-identity exclusion and mapping storage are separately tested against PostgreSQL in the access owner.
type policyAccess struct{ access.Service }

func (policyAccess) User(ctx context.Context) (string, error) {
	current := bizctxcap.CurrentFromContext(ctx)
	if current.UserID <= 0 || current.TenantID != 0 {
		return "", domain.Denied()
	}
	return strconv.Itoa(current.UserID), nil
}

func (s policyAccess) Operator(ctx context.Context, permission string) (string, error) {
	id, err := s.User(ctx)
	if err != nil {
		return "", err
	}
	current := bizctxcap.CurrentFromContext(ctx)
	if current.DataScopeUnsupported || (current.DataScope != 1 && current.DataScope != 2) || !slices.Contains(current.Permissions, permission) {
		return "", domain.Denied()
	}
	return id, nil
}

// testHostConfig exposes only the ordinary sys_config capability used by pricing.
type testHostConfig struct {
	hostconfigcap.Service
	rows *testRows
}

func (h testHostConfig) SysConfig() hostconfigcap.SysConfigService { return h.rows }

// testRows records the official key and manageability contract, copying JSON as the host owner does.
type testRows struct {
	hostconfigcap.SysConfigService
	mu         sync.Mutex
	value      string
	reads      int
	writes     int
	failWrite  bool
	invalidKey bool
	manageable bool
}

func (r *testRows) BatchGet(_ context.Context, keys []hostconfigcap.SysConfigKey) (*capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey], error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reads++
	if len(keys) != 1 || keys[0] != policyKey {
		r.invalidKey = true
	}
	out := &capmodel.BatchResult[*hostconfigcap.SysConfigInfo, hostconfigcap.SysConfigKey]{Items: map[hostconfigcap.SysConfigKey]*hostconfigcap.SysConfigInfo{}}
	if r.value != "" {
		out.Items[policyKey] = &hostconfigcap.SysConfigInfo{Key: policyKey, Value: r.value}
	} else {
		out.MissingIDs = []hostconfigcap.SysConfigKey{policyKey}
	}
	return out, nil
}
func (r *testRows) SetValue(_ context.Context, key hostconfigcap.SysConfigKey, value string, options *hostconfigcap.SetSysConfigValueOptions) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failWrite {
		return gerror.New("host configuration write failed")
	}
	r.writes++
	r.value = value
	if key != policyKey {
		r.invalidKey = true
	}
	r.manageable = options == nil || options.SystemManageable == nil || *options.SystemManageable
	return nil
}

// testPolicyLock models contention without introducing any runtime synchronization outside the official lock capability.
type testPolicyLock struct {
	mu       sync.Mutex
	held     bool
	releases int
	invalid  bool
}

func (l *testPolicyLock) Acquire(_ context.Context, in lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in.Name != policyLock || in.Lease != time.Minute {
		l.invalid = true
	}
	if l.held {
		return &lockcap.AcquireOutput{}, nil
	}
	l.held = true
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "owner-ticket"}, nil
}
func (l *testPolicyLock) Renew(context.Context, lockcap.RenewInput) (*lockcap.RenewOutput, error) {
	return &lockcap.RenewOutput{}, nil
}
func (l *testPolicyLock) Release(_ context.Context, in lockcap.ReleaseInput) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if in.Name != policyLock || in.Ticket != "owner-ticket" {
		l.invalid = true
	}
	l.held = false
	l.releases++
	return nil
}

// TestPolicyGovernance checks defaults, separate permissions, tenant isolation and optimistic concurrency.
func TestPolicyGovernance(t *testing.T) {
	rows := &testRows{}
	locks := &testPolicyLock{}
	svc, err := New(policyAccess{}, testHostConfig{rows: rows}, locks)
	if err != nil {
		t.Fatal(err)
	}
	admin := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 740001, DataScope: 1, Permissions: []string{"l3dp:pricing:read", "l3dp:pricing:write"}})
	public := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 740002})
	initial, err := svc.GetPublic(public)
	if err != nil || initial.Version != 0 || initial.MinimumMaterialFen != 100 || initial.StartFeePerPieceFen != 0 || initial.ShippingFeeFen != 800 || initial.ExpressFirstFeeFen != 1200 || initial.PackagingWeightG != 200 || initial.ExpeditedRateBps != 2000 || len(initial.PostProcesses) != 2 || rows.reads != 1 {
		t.Fatalf("wrong defaults %+v %v", initial, err)
	}
	if _, err := svc.Get(public); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("customer read admin policy", err)
	}
	if _, err := svc.Update(public, Policy{}); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("customer changed policy", err)
	}
	tenant := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 740001, TenantID: 9, DataScope: 1, Permissions: []string{"l3dp:pricing:read", "l3dp:pricing:write"}})
	if _, err := svc.GetPublic(tenant); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("tenant consumed platform policy", err)
	}
	if _, err := svc.Update(tenant, Policy{}); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("tenant modified platform policy", err)
	}
	if _, err := svc.GetPublic(t.Context()); !bizerr.Is(err, domain.CodeDenied) {
		t.Fatal("anonymous pricing read allowed", err)
	}
	in := Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, StartFeePerPieceFen: 100, ShippingFeeFen: 200, ExpeditedRateBps: 2000, PostProcesses: []PostProcess{{Code: "polish", Name: "打磨", RateBps: 500, Enabled: true}, {Code: "disabled", Name: "停用项", Enabled: false}}}
	saved, err := svc.Update(admin, in)
	if err != nil || saved.Version != 1 || rows.writes != 1 || rows.manageable || rows.invalidKey || locks.invalid || locks.held {
		t.Fatalf("owner persistence contract violated %+v %v rows=%+v", saved, err, rows)
	}
	projection, err := svc.GetPublic(public)
	if err != nil || projection.Version != 1 || len(projection.PostProcesses) != 1 || projection.PostProcesses[0].Code != "polish" {
		t.Fatalf("public options exposed disabled values %+v %v", projection, err)
	}
	complete, err := svc.Get(admin)
	if err != nil || len(complete.PostProcesses) != 2 {
		t.Fatal("admin lost disabled choices", complete, err)
	}
	if _, err := svc.Update(admin, in); !bizerr.Is(err, domain.CodeConflict) {
		t.Fatal("stale version accepted", err)
	}
	// Two concurrent editors start from the same policy version; exactly one may persist version two.
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for range 2 {
		wg.Go(func() { _, err := svc.Update(admin, saved); outcomes <- err })
	}
	wg.Wait()
	close(outcomes)
	success, conflict := 0, 0
	for err := range outcomes {
		if err == nil {
			success++
		} else if bizerr.Is(err, domain.CodeConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 || rows.writes != 2 || locks.held {
		t.Fatalf("concurrent edits lost version safety: success=%d conflict=%d writes=%d", success, conflict, rows.writes)
	}
	current, err := svc.Get(admin)
	if err != nil || current.Version != 2 {
		t.Fatal("wrong committed version", current, err)
	}
	rows.failWrite = true
	if _, err := svc.Update(admin, current); err == nil || locks.held {
		t.Fatal("write failure leaked lock or fabricated success", err)
	}
	rows.failWrite = false
	rows.value = `{"shippingFeeFen":0,"version":5,"startFeePerPieceFen":300,"expeditedFeeFen":1500,"postProcesses":[{"code":"demo_paint","name":"基础上色","unitAmountFen":800,"enabled":true}]}`
	migrated, err := svc.Get(admin)
	if err != nil || migrated.ShippingFeeFen != 0 || migrated.StandardExtraFeeFen != 200 || migrated.ExpressFirstFeeFen != 1200 || migrated.Version != 5 || migrated.StartFeePerPieceFen != 300 || migrated.MinimumMaterialFen != 100 || migrated.ExpeditedRateBps != 2000 || len(migrated.PostProcesses) != 2 || migrated.PostProcesses[0].RateBps != 500 || migrated.PostProcesses[1].RateBps != 1000 {
		t.Fatalf("stored prices changed: %+v %v", migrated, err)
	}
	rows.value = `{"shippingFeeFen":-1}`
	if _, err := svc.GetPublic(public); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatal("invalid stored policy silently became free", err)
	}
	rows.value = `{"version":2,"unknown":"bad"}`
	if _, err := svc.GetPublic(public); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatal("unrecognized stored policy accepted", err)
	}
	rows.value = `null`
	if _, err := svc.GetPublic(public); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatal("stored null policy silently became free", err)
	}
}

// TestExactCalculation proves a whole quotation computes against one supplied policy snapshot without configuration reads.
func TestExactCalculation(t *testing.T) {
	policy := Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, Version: 7, StartFeePerPieceFen: 100, ShippingFeeFen: 200, ExpeditedRateBps: 2000, PostProcesses: []PostProcess{{Code: "polish", Name: "打磨", RateBps: 500, Enabled: true}, {Code: "dye", Name: "染色", RateBps: 1000, Enabled: true}, {Code: "off", Name: "停用", Enabled: false}}}
	result, err := Calculate(policy, CalculationInput{MaterialGoodsAmountFen: 1700, Expedited: true, Lines: []LineInput{{EstimatedWeightG: "1", Quantity: 2, PostProcessCodes: []string{"polish", "dye"}}, {EstimatedWeightG: "1", Quantity: 3, PostProcessCodes: []string{"polish", "dye"}}}})
	if err != nil || result.PolicyVersion != 7 || result.StartFeeFen != 500 || result.BasePrintingFen != 2200 || result.PostProcessFen != 400 || result.ShippingFeeFen != 200 || result.ExpeditedFeeFen != 450 || result.TotalFeeFen != 1550 || len(result.Lines) != 2 || len(result.PostProcesses) != 2 || result.PostProcesses[0].AmountFen != 150 || result.PostProcesses[1].AmountFen != 250 {
		t.Fatalf("wrong exact fee breakdown %+v %v", result, err)
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatal("policy is not a JSON document")
	}
	free, err := Calculate(Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000}, CalculationInput{Lines: []LineInput{{EstimatedWeightG: "1", Quantity: 5}}})
	if err != nil || free.TotalFeeFen != 0 || free.ExpeditedFeeFen != 0 {
		t.Fatal("default fees not zero", free, err)
	}
	for _, line := range []LineInput{{EstimatedWeightG: "1", Quantity: 0}, {EstimatedWeightG: "1", Quantity: MaxQuantity + 1}, {EstimatedWeightG: "1", Quantity: 1, PostProcessCodes: []string{"missing"}}, {EstimatedWeightG: "1", Quantity: 1, PostProcessCodes: []string{"off"}}, {EstimatedWeightG: "1", Quantity: 1, PostProcessCodes: []string{"polish", "polish"}}} {
		if _, err := Calculate(policy, CalculationInput{Lines: []LineInput{line}}); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("invalid selection accepted %+v %v", line, err)
		}
	}
	for _, bad := range []Policy{{MinimumMaterialFen: -1}, {MinimumMaterialFen: MaxFeeFen + 1}, {ExpeditedRateBps: 10001}, {PostProcesses: []PostProcess{{Code: "polish", Name: "P", RateBps: -1}}}, {ShippingFeeFen: -1}, {StartFeePerPieceFen: MaxFeeFen + 1}, {Version: -1}, {PostProcesses: []PostProcess{{Code: "same", Name: "A"}, {Code: "same", Name: "B"}}}, {PostProcesses: []PostProcess{{Code: "bad code", Name: "A"}}}, {PostProcesses: []PostProcess{{Code: "ok", Name: " "}}}} {
		bad.StandardFirstWeightG, bad.StandardExtraWeightG, bad.ExpressFirstWeightG, bad.ExpressExtraWeightG = 1000, 1000, 1000, 1000
		if err := Validate(bad); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("invalid policy accepted %+v %v", bad, err)
		}
	}
	if err := Validate(Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, PostProcesses: make([]PostProcess, MaxPostProcesses+1)}); err == nil {
		t.Fatal("unbounded policy options accepted")
	}
	if err := Validate(Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, PostProcesses: []PostProcess{{Code: "long", Name: strings.Repeat("中", 65)}}}); err == nil {
		t.Fatal("oversized Unicode option name accepted")
	}
	if _, err := Calculate(policy, CalculationInput{Lines: make([]LineInput, MaxLines+1)}); err == nil {
		t.Fatal("unbounded quotation accepted")
	}
	if _, err := add(math.MaxInt64, 1); err == nil {
		t.Fatal("money overflow wrapped")
	}
}

// TestPercentageSteps checks sub-fen remainders, exact steps and overflow without floating point.
func TestPercentageSteps(t *testing.T) {
	for _, tc := range []struct{ base, rate, want int64 }{
		{0, 2000, 0}, {1, 1, 50}, {1000, 500, 50}, {1001, 500, 100}, {2200, 500, 150}, {2200, 1000, 250}, {2200, 2000, 450}, {2500, 2000, 500}, {math.MaxInt64, 0, 0},
	} {
		got, err := roundedCharge(tc.base, tc.rate)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: got %d %v", tc, got, err)
		}
	}
	if _, err := roundedCharge(math.MaxInt64, 10000); err == nil {
		t.Fatal("rounding overflow accepted")
	}
}
