// This file verifies Shanghai calendar boundaries, exact financial facts and merchant isolation using rollback-only PostgreSQL fixtures.

package insight

import (
	"context"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

type testContext struct{}

func (testContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentFromContext(ctx)
}

type testAuthorization struct{ authz.Service }

func (testAuthorization) HasPermission(ctx context.Context, key authz.PermissionKey) (bool, error) {
	u := bizctxcap.CurrentFromContext(ctx)
	return u.IsSuperAdmin || slices.Contains(u.Permissions, string(key)), nil
}

// BatchHasPermissions exposes the same per-request grants used by the host owner when access resolves a shop identity.
func (s testAuthorization) BatchHasPermissions(ctx context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
	out := make(map[authz.PermissionKey]bool, len(keys))
	for _, key := range keys {
		allowed, err := s.HasPermission(ctx, key)
		if err != nil {
			return nil, err
		}
		out[key] = allowed
	}
	return out, nil
}

// TestShanghaiWindows proves UTC midnight does not split local-business days and money never wraps.
func TestShanghaiWindows(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	s := &serviceImpl{zone: zone}
	now := time.Date(2026, 12, 1, 16, 0, 1, 0, time.UTC)
	days := s.windows(now)
	if len(days) != 8 || days[6].Format(time.DateOnly) != "2026-12-02" || days[0].Format(time.DateOnly) != "2026-11-26" || !days[7].Equal(now) {
		t.Fatalf("wrong Shanghai interval: %v", days)
	}
	if days[6].UTC().Hour() != 16 {
		t.Fatal("business midnight must be UTC16")
	}
	if _, err := plus(math.MaxInt64, 1); err == nil {
		t.Fatal("money overflow accepted")
	}
}

// TestOperatingFacts isolates every fixture in an outer transaction even when a child assertion fails.
func TestOperatingFacts(t *testing.T) {
	old := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", old); err != nil {
			t.Error(err)
		}
	})
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor)
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback operating-facts fixture")
	admin := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 720001, IsSuperAdmin: true, DataScope: 1})
	err = dao.Shop.Transaction(admin, func(ctx context.Context, _ gdb.TX) error {
		t.Run("cash facts scopes and pending", func(t *testing.T) {
			// Independent platform baseline tolerates unrelated fixtures without depending on their values.
			baseline, err := svc.Platform(ctx)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			code := "insight-fixture"
			ids := make([]int64, 0, 2)
			for i := range 2 {
				id, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: code + strconv.Itoa(i), Name: "统计门店", CommissionRateBps: 1000}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, id)
				if _, err := dao.ShopUser.Ctx(ctx).Data(do.ShopUser{ShopId: id, HostUserId: strconv.Itoa(720002 + i), Status: domain.Active}).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "720004", ShopId: ids[0], BoundAt: &now, RegisteredAt: &now}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			otherCustomer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "720005", ShopId: ids[1], BoundAt: &now, RegisteredAt: &now}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			model, err := dao.Model.Ctx(ctx).Data(do.Model{CustomerId: customer, SourceFileId: "insight-model", SizeBytes: 10, Sha256: strings.Repeat("a", 64), Extension: "stl"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: code, Name: "材料后续工艺已改变", ProcessCode: "CURRENT", DensityGCm3: "1", PricePerGramFen: "1"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			var paidID, refundedID int64
			factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: code, Name: "统计工厂", ContactName: "联系人", ContactPhone: "13800000000", Address: "取件地址"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			for i, state := range []domain.Status{domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment, domain.Shipped, domain.Refunded} {
				paidAt := now
				if i == 1 {
					paidAt = now.Add(-24 * time.Hour)
				}
				in := do.Order{OrderNo: code + strconv.Itoa(i), CustomerId: customer, ShopId: ids[0], Status: state, ReviewStatus: domain.ReviewPending, ReceiverSnapshot: "{}", GoodsAmountFen: 9000, ShippingAmountFen: 1000, TotalAmountFen: 10000, PaidAmountFen: 10000, PaidGoodsAmountFen: 9000, CommissionRateBps: 1000, CommissionAmountFen: 900, PaidAt: &paidAt, IdempotencyKey: code + strconv.Itoa(i), RequestHash: strings.Repeat("b", 64)}
				if state != domain.PendingReview && state != domain.Refunded {
					in.ReviewStatus = domain.ReviewApproved
					in.ReviewedBy = "720001"
					in.ReviewedAt = &now
					in.FactoryId = factory
					in.AssignedAt = &now
				}
				if state == domain.Producing || state == domain.PendingShipment || state == domain.Shipped {
					in.ProductionStartedAt = &now
				}
				if state == domain.PendingShipment || state == domain.Shipped {
					in.ProductionFinishedAt = &now
				}
				if state == domain.Refunded {
					in.RefundedAt = &now
				}
				order, err := dao.Order.Ctx(ctx).Data(in).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				payment, err := dao.Payment.Ctx(ctx).Data(do.Payment{OrderId: order, PaymentNo: code + strconv.Itoa(i), ProviderTradeNo: code + strconv.Itoa(i), AmountFen: 10000, Status: domain.Success, PaidAt: &paidAt}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					paidID = order
				}
				if state == domain.Refunded {
					refundedID = order
					if _, err := dao.Refund.Ctx(ctx).Data(do.Refund{OrderId: order, PaymentId: payment, RefundNo: code, ProviderRefundNo: code, AmountFen: 10000, ReasonType: "before_review_cancel", Reason: "fixture", Status: domain.Success, RefundedAt: &now}).Insert(); err != nil {
						t.Fatal(err)
					}
				}
			}
			// Unpaid and pending provider attempts must not appear as successful cash.
			unpaid, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: code + "unpaid", CustomerId: otherCustomer, ShopId: ids[1], ReceiverSnapshot: "{}", GoodsAmountFen: 10000, TotalAmountFen: 10000, IdempotencyKey: code, RequestHash: strings.Repeat("c", 64)}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := dao.Payment.Ctx(ctx).Data(do.Payment{OrderId: unpaid, PaymentNo: code + "unknown", AmountFen: 10000, Status: domain.Unknown}).Insert(); err != nil {
				t.Fatal(err)
			}
			// The process histogram must use the immutable order-line snapshot, never current material configuration.
			if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: paidID, ModelId: model, MaterialId: material, ProcessCode: "FDM", MaterialSnapshot: `{"processCode":"FDM"}`, PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 2, EstimatedWeightG: "1", UnitAmountFen: 4500, GoodsAmountFen: 9000}).Insert(); err != nil {
				t.Fatal(err)
			}
			// Unpaid and refunded orders are not closed deals and must stay out of the process histogram.
			for order, process := range map[int64]string{unpaid: "UNPAID", refundedID: "REFUNDED"} {
				if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: order, ModelId: model, MaterialId: material, ProcessCode: process, MaterialSnapshot: `{}`, PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 1, EstimatedWeightG: "1", UnitAmountFen: 9000, GoodsAmountFen: 9000}).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			local := now.In(time.FixedZone("Shanghai", 8*3600))
			monday := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location()).AddDate(0, 0, -(int(local.Weekday())+6)%7)
			for i, shop := range ids {
				if _, err := dao.Settlement.Ctx(ctx).Data(do.Settlement{ShopId: shop, SettlementNo: code + strconv.Itoa(i), PeriodStart: monday.AddDate(0, 0, -7).Format(time.DateOnly), PeriodEnd: monday.Format(time.DateOnly), CutoffAt: &monday, OrderCount: 1, GoodsAmountFen: 9000, CommissionAmountFen: 900, PayeeSnapshot: "{}", Status: domain.Generated}).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			mine := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 720002, DataScope: 4, Permissions: []string{"l3dp:shop:view"}})
			other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 720003, DataScope: 4, Permissions: []string{"l3dp:shop:view"}})
			result, err := svc.Shop(mine)
			if err != nil {
				t.Fatal(err)
			}
			if result.ShopID != ids[0] || result.Today.OrderCount != 6 || result.Last7Days.ReceivedFen != 60000 || result.Today.ReceivedFen != 50000 || result.Today.RefundedFen != 10000 || result.Last7Days.PaidGoodsFen != 54000 || result.Last7Days.CommissionFen != 5400 {
				t.Fatalf("wrong cash facts %+v", result)
			}
			if len(result.Daily) != 7 || len(result.RecentOrders) != 6 || result.Pending.Review != 1 || result.Pending.Production != 1 || result.Pending.Producing != 1 || result.Pending.Shipment != 1 || result.Pending.Completion != 1 || result.Pending.Payout != 1 || result.Pending.PayoutFen != 900 {
				t.Fatalf("wrong queues or bounds %+v", result)
			}
			if len(result.Processes) != 1 || result.Processes[0].Code != "FDM" || result.Processes[0].ItemCount != 1 || result.Processes[0].Quantity != 2 {
				t.Fatalf("current material leaked into process histogram %+v", result.Processes)
			}
			second, err := svc.Shop(other)
			if err != nil || second.Today.OrderCount != 1 || second.Today.ReceivedFen != 0 || len(second.Processes) != 0 {
				t.Fatalf("cross-shop leakage %+v %v", second, err)
			}
			all, err := svc.Platform(ctx)
			if err != nil || all.Today.OrderCount-baseline.Today.OrderCount != 7 || all.Last7Days.ReceivedFen-baseline.Last7Days.ReceivedFen != 60000 {
				t.Fatalf("platform totals %+v %v", all, err)
			}
			if _, err := svc.Platform(mine); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("merchant accessed platform dashboard", err)
			}
			restricted := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 720002, DataScope: 4, Permissions: []string{"l3dp:dashboard:read"}})
			if _, err := svc.Platform(restricted); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("restricted role accessed whole-platform facts", err)
			}
			if _, err := svc.Shop(ctx); err == nil {
				t.Fatal("operator without mapping accessed arbitrary shop")
			}
			// The total counts rows (not pieces) and includes all groups beyond the top twenty.
			for i := range 21 {
				process := "PROCESS-" + strconv.Itoa(i)
				mid, err := dao.Material.Ctx(ctx).Data(do.Material{Code: code + strconv.Itoa(i), Name: process, ProcessCode: process, DensityGCm3: "1", PricePerGramFen: "1"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: paidID, ModelId: model, MaterialId: mid, ProcessCode: process, MaterialSnapshot: "{}", PrintSpec: "{}", PricingSnapshot: "{}", Quantity: 2, EstimatedWeightG: "1", UnitAmountFen: 1, GoodsAmountFen: 2}).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			capped, err := svc.Shop(mine)
			if err != nil || len(capped.Processes) != 20 || capped.OtherProcessItems != 2 {
				t.Fatalf("unexpected process breakdown: %+v, %v", capped, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
