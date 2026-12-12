// This file verifies bounded factory compatibility, configured queue space and deterministic advisory ranking.

package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// TestFactoryEditVersionConflicts preserves the first editor's data when a second editor saves an older snapshot.
func TestFactoryEditVersionConflicts(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback factory version fixture")
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410020, IsSuperAdmin: true, DataScope: 1})
	err = dao.Factory.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("stale edit", func(t *testing.T) {
			input := FactoryInput{Code: "versioned-factory", Name: "原工厂", ContactName: "取件人", ContactPhone: "13800000000", Province: "四川省", City: "成都市", Address: "原地址", Status: string(domain.Active), SupportedProcessCodes: []string{"FDM"}}
			invalid := input
			invalid.City = " "
			if _, err := svc.SaveFactory(ctx, 0, invalid); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("factory without a pickup city accepted: %v", err)
			}
			id, err := svc.SaveFactory(ctx, 0, input)
			if err != nil {
				t.Fatal(err)
			}
			page, err := svc.Factories(ctx, Query{Page: 1, PageSize: 20, Keyword: input.Name})
			if err != nil {
				t.Fatal(err)
			}
			var current Factory
			for _, item := range page.Items {
				if item.ID == id {
					current = item
				}
			}
			if current.ID != id || current.Version != 0 {
				t.Fatalf("initial version unavailable: %+v", current)
			}
			first, stale := current.FactoryInput, current.FactoryInput
			first.Name, first.Address = "先保存的名称", "先保存的地址"
			if _, err := svc.SaveFactory(ctx, id, first); err != nil {
				t.Fatal(err)
			}
			stale.Name, stale.Address = "后保存的旧页面", "旧地址"
			if _, err := svc.SaveFactory(ctx, id, stale); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatalf("stale factory overwrote newer edit: %v", err)
			}
			var row *entity.Factory
			if err := dao.Factory.Ctx(ctx).Where(do.Factory{Id: id}).Scan(&row); err != nil {
				t.Fatal(err)
			}
			projected, err := factoryProjection(row)
			if err != nil || row.Version != 1 || row.Name != first.Name || row.Address != first.Address || projected.Version != 1 {
				t.Fatalf("CAS failed or version not projected: %+v %+v %v", row, projected, err)
			}
			fresh := projected.FactoryInput
			fresh.Name = "重新加载后保存"
			if _, err := svc.SaveFactory(ctx, id, fresh); err != nil {
				t.Fatal(err)
			}
			fresh.Version = -1
			if _, err := svc.SaveFactory(ctx, id, fresh); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("negative version accepted: %v", err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// TestFactoryConfiguration rejects malformed capabilities and normalizes duplicate choices without altering caller input.
func TestFactoryConfiguration(t *testing.T) {
	source := []string{"SLA", "FDM", "FDM"}
	got, err := normalizeFactoryProcesses(source)
	if err != nil || !slices.Equal(got, []string{"FDM", "SLA"}) || !slices.Equal(source, []string{"SLA", "FDM", "FDM"}) {
		t.Fatalf("unexpected process normalization %v %v", got, err)
	}
	for _, codes := range [][]string{{""}, {"bad process"}, {strings.Repeat("x", 33)}, make([]string, 51)} {
		if _, err := normalizeFactoryProcesses(codes); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("invalid capability accepted %v: %v", codes, err)
		}
	}
}

// TestFactoryShortlistBound keeps recommendation output stable and capped independently of scan order.
func TestFactoryShortlistBound(t *testing.T) {
	factories := make([]Factory, 25)
	for i := range factories {
		factories[i] = Factory{ID: int64(25 - i), FactoryInput: FactoryInput{Status: string(domain.Active), City: "成都市", SupportedProcessCodes: []string{"FDM"}}}
	}
	got := rankedFactories([]string{"FDM"}, "成都市", factories)
	if len(got) != 20 || got[0].Factory.ID != 1 || got[19].Factory.ID != 20 {
		t.Fatalf("shortlist cap or tie-break changed: %+v", got)
	}
}

// TestFactorySuggestions uses rollback-only referents and never bypasses deletion or immutable order guards.
func TestFactorySuggestions(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	admin := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 750001, IsSuperAdmin: true, DataScope: 1})
	rollback := gerror.New("rollback factory suggestions fixture")
	err = dao.Factory.Transaction(admin, func(ctx context.Context, _ gdb.TX) error {
		t.Run("compatibility ranking and safeguards", func(t *testing.T) {
			now := time.Now().UTC()
			customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "750002", RegisteredAt: &now}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			model, err := dao.Model.Ctx(ctx).Data(do.Model{CustomerId: customer, SourceFileId: "factory-suggestion-model", SizeBytes: 10, Sha256: strings.Repeat("c", 64), Extension: "stl"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: "factory-suggest-mat", Name: "FDM", ProcessCode: "CURRENT-CHANGED", DensityGCm3: "1", PricePerGramFen: "1"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			makeOrder := func(key string, status domain.Status, factory int64) int64 {
				in := do.Order{OrderNo: key, CustomerId: customer, Status: status, ReviewStatus: domain.ReviewApproved, ReviewedBy: "750001", ReviewedAt: &now, ReceiverSnapshot: `{"city":"成都市"}`, GoodsAmountFen: 10000, TotalAmountFen: 10000, PaidAmountFen: 10000, PaidGoodsAmountFen: 10000, PaidAt: &now, IdempotencyKey: key, RequestHash: strings.Repeat("d", 64)}
				if status == domain.PendingReview {
					in.ReviewStatus = domain.ReviewPending
					in.ReviewedBy = nil
					in.ReviewedAt = nil
				}
				if factory > 0 {
					in.FactoryId = factory
					in.AssignedAt = &now
				}
				if status == domain.Producing || status == domain.PendingShipment {
					in.ProductionStartedAt = &now
				}
				if status == domain.PendingShipment {
					in.ProductionFinishedAt = &now
				}
				id, err := dao.Order.Ctx(ctx).Data(in).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			target := makeOrder("factory-suggest-target", domain.PendingProduction, 0)
			for _, process := range []string{"FDM", "SLA"} {
				if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: target, ModelId: model, MaterialId: material, ProcessCode: process, MaterialSnapshot: "{}", PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 1, EstimatedWeightG: "1", UnitAmountFen: 5000, GoodsAmountFen: 5000}).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			factories := make([]int64, 0, 8)
			for i := range 8 {
				input := FactoryInput{Code: fmt.Sprintf("factory-suggest-%d", i), Name: "推荐工厂", ContactName: "取件人", ContactPhone: "13800000000", Province: "四川省", City: "成都市", Address: "取件地址", Status: string(domain.Active), SupportedProcessCodes: []string{"SLA", "FDM", "FDM"}}
				if i == 2 {
					input.City = "北京市"
				}
				if i == 3 {
					input.SupportedProcessCodes = []string{"FDM"}
				}
				if i == 4 {
					input.MaxConcurrentOrders = 1
				}
				if i == 5 {
					input.Status = string(domain.Disabled)
				}
				id, err := svc.SaveFactory(ctx, 0, input)
				if err != nil {
					t.Fatal(err)
				}
				factories = append(factories, id)
			}
			if err := svc.DeleteFactory(ctx, factories[6]); err != nil {
				t.Fatal(err)
			}
			for _, limit := range []int{-1, 10001} {
				if _, err := svc.SaveFactory(ctx, 0, FactoryInput{Code: "invalid-queue-limit", Name: "边界", ContactName: "取件人", ContactPhone: "13800000000", Province: "四川省", City: "成都市", Address: "取件地址", Status: string(domain.Active), MaxConcurrentOrders: limit}); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatal("invalid queue limit accepted", err)
				}
			}
			page, err := svc.Factories(ctx, Query{Page: 1, PageSize: 100, Keyword: "推荐工厂"})
			if err != nil {
				t.Fatal(err)
			}
			for _, factory := range page.Items {
				if factory.ID == factories[4] && (!slices.Equal(factory.SupportedProcessCodes, []string{"FDM", "SLA"}) || factory.MaxConcurrentOrders != 1) {
					t.Fatalf("capability configuration did not round trip: %+v", factory)
				}
			}
			makeOrder("factory-suggest-queue1", domain.PendingProduction, factories[0])
			makeOrder("factory-suggest-queue2", domain.Producing, factories[0])
			makeOrder("factory-suggest-full", domain.PendingProduction, factories[4])
			makeOrder("factory-suggest-finished", domain.PendingShipment, factories[7])
			result, err := svc.SuggestFactories(ctx, target)
			if err != nil {
				t.Fatal(err)
			}
			if result.Reason != "" || !slices.Equal(result.RequiredProcessCodes, []string{"FDM", "SLA"}) || len(result.Candidates) != 4 {
				t.Fatalf("wrong compatible shortlist %+v", result)
			}
			for i, want := range []int64{factories[1], factories[7], factories[0], factories[2]} {
				if result.Candidates[i].Factory.ID != want {
					t.Fatalf("unstable recommendation rank %+v", result.Candidates)
				}
			}
			if !result.Candidates[0].SameCity || result.Candidates[2].QueueCount != 2 || result.Candidates[3].SameCity {
				t.Fatalf("city or queue facts are fabricated %+v", result.Candidates)
			}
			var unchanged *entity.Order
			if err := dao.Order.Ctx(ctx).Where(do.Order{Id: target}).Scan(&unchanged); err != nil || unchanged.FactoryId != 0 || unchanged.Status != string(domain.PendingProduction) {
				t.Fatal("recommendation modified order", unchanged, err)
			}
			for _, permissions := range [][]string{{"l3dp:factories:read"}, {"l3dp:orders:read"}} {
				restricted := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 750003, DataScope: 1, Permissions: permissions})
				if _, err := svc.SuggestFactories(restricted, target); !bizerr.Is(err, domain.CodeDenied) {
					t.Fatal("one-sided permission allowed recommendations", err)
				}
			}
			if _, err := svc.SuggestFactories(ctx, 9223372036854775807); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatal("missing order did not conceal existence", err)
			}
			if _, err := svc.SuggestFactories(ctx, 0); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatal("invalid order identifier accepted", err)
			}
			invalid := makeOrder("factory-suggest-invalid", domain.PendingReview, 0)
			if _, err := svc.SuggestFactories(ctx, invalid); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatal("unapproved order accepted", err)
			}
			unknown := makeOrder("factory-suggest-unknown", domain.PendingProduction, 0)
			if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: unknown, ModelId: model, MaterialId: material, MaterialSnapshot: "{}", PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 1, EstimatedWeightG: "1", UnitAmountFen: 10000, GoodsAmountFen: 10000}).Insert(); err != nil {
				t.Fatal(err)
			}
			missing, err := svc.SuggestFactories(ctx, unknown)
			if err != nil || missing.Reason != SuggestionUnknownProcess || len(missing.Candidates) != 0 {
				t.Fatal("unknown snapshot invented a compatible process", missing, err)
			}
			unmatched := makeOrder("factory-suggest-unmatched", domain.PendingProduction, 0)
			if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: unmatched, ModelId: model, MaterialId: material, ProcessCode: "SLS", MaterialSnapshot: "{}", PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 1, EstimatedWeightG: "1", UnitAmountFen: 10000, GoodsAmountFen: 10000}).Insert(); err != nil {
				t.Fatal(err)
			}
			noMatch, err := svc.SuggestFactories(ctx, unmatched)
			if err != nil || noMatch.Reason != SuggestionNoMatch || len(noMatch.Candidates) != 0 {
				t.Fatal("incompatible process received fallback factory", noMatch, err)
			}
			// One bulk write crosses the scan guard; no candidate query may silently ignore factories past the cap.
			extra := make([]do.Factory, 501)
			for i := range extra {
				extra[i] = do.Factory{Code: fmt.Sprintf("suggest-overflow-%03d", i), Name: "数量边界", ContactName: "取件人", ContactPhone: "13800000000", Province: "四川省", City: "成都市", Address: "取件地址"}
			}
			if _, err := dao.Factory.Ctx(ctx).Data(extra).Insert(); err != nil {
				t.Fatal(err)
			}
			guarded, err := svc.SuggestFactories(ctx, target)
			if err != nil || guarded.Reason != SuggestionTooManyFactories || len(guarded.Candidates) != 0 {
				t.Fatal("unbounded factory scan accepted", guarded, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
