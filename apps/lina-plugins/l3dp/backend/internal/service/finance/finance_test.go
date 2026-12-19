// This file validates real weekly reservation, cutoff and payout behavior against isolated PostgreSQL fixtures.

package finance

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// financeAccess permits the test operator while independently selecting merchant scope.
type financeAccess struct{ shop int64 }

func (f *financeAccess) Operator(context.Context, string) (string, error)  { return "finance-test", nil }
func (f *financeAccess) User(context.Context) (string, error)              { return "finance-test", nil }
func (f *financeAccess) RegisteredCustomer(context.Context) (int64, error) { return 0, domain.Denied() }
func (f *financeAccess) Customer(context.Context) (int64, error)           { return 0, domain.Denied() }
func (f *financeAccess) Shop(context.Context) (int64, error)               { return f.shop, nil }
func (f *financeAccess) HasShopIdentity(context.Context) (bool, error)     { return f.shop > 0, nil }

// TestWeekBoundary proves the business date is Shanghai midnight, independent of the server's UTC day.
func TestWeekBoundary(t *testing.T) {
	svc, err := New(&financeAccess{})
	if err != nil {
		t.Fatal(err)
	}
	s := svc.(*serviceImpl)
	start, end, err := s.week("", time.Date(2026, 11, 29, 16, 0, 0, 0, time.UTC))
	if err != nil || start.Format(time.DateOnly) != "2026-11-23" || end.UTC().Format(time.RFC3339) != "2026-11-29T16:00:00Z" {
		t.Fatalf("wrong natural week %v %v %v", start, end, err)
	}
	if _, _, err = s.week("2026-11-30", time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("unclosed week accepted")
	}
	if _, _, err = s.week("2026-11-24", time.Now()); err == nil {
		t.Fatal("non-Monday accepted")
	}
}

// TestWeeklySettlement reserves orders exactly once and retains stopped-shop historical earnings.
func TestWeeklySettlement(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	if err := gdb.AddConfigNode("default", gdb.ConfigNode{Link: link}); err != nil {
		t.Fatal(err)
	}
	actor := &financeAccess{}
	svc, err := New(actor)
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback finance fixture")
	err = dao.Shop.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("statement lifecycle", func(t *testing.T) {
			number, err := domain.Number("T")
			if err != nil {
				t.Fatal(err)
			}
			shop, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: number, Name: "结算测试店"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			actor.shop = shop
			boundAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: number, ShopId: shop, BoundAt: &boundAt}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: number, Name: "结算测试工厂", ContactName: "contact", ContactPhone: "123", Address: "address"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			makeOrder := func(completed string) int64 {
				t.Helper()
				at, err := time.Parse(time.RFC3339, completed)
				if err != nil {
					t.Fatal(err)
				}
				no, err := domain.Number("O")
				if err != nil {
					t.Fatal(err)
				}
				delivered := at.Add(-domain.AfterSaleWindow)
				id, err := dao.Order.Ctx(ctx).Data(do.Order{DeliveredAt: &delivered, OrderNo: no, CustomerId: customer, ShopId: shop, FactoryId: factory, AssignedAt: &at, ProductionStartedAt: &at, ProductionFinishedAt: &at, Status: domain.Completed, ReviewStatus: domain.ReviewApproved, ReviewedBy: "operator", ReviewedAt: &at, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, ShippingAmountFen: 100, RushAmountFen: 50, TotalAmountFen: 1150, PaidAmountFen: 1150, PaidGoodsAmountFen: 1000, CommissionRateBps: 1000, CommissionAmountFen: 100, PaidAt: &at, CompletedAt: &at, IdempotencyKey: no, RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			makeOrder("2026-11-10T10:00:00Z")
			exact := makeOrder("2026-11-22T15:59:59Z")
			cutoff := time.Date(2026, 11, 22, 16, 0, 0, 0, time.UTC)
			delivered := cutoff.Add(-domain.AfterSaleWindow)
			if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: exact}).Data(do.Order{DeliveredAt: &delivered}).Update(); err != nil {
				t.Fatal(err)
			}
			if ok, err := settlementCandidates(ctx, cutoff.Add(-time.Millisecond)).Where(do.Order{Id: exact}).Exist(); err != nil || ok {
				t.Fatalf("eligible before 72 hours: %v %v", ok, err)
			}
			if ok, err := settlementCandidates(ctx, cutoff).Where(do.Order{Id: exact}).Exist(); err != nil || !ok {
				t.Fatalf("not eligible at 72 hours: %v %v", ok, err)
			}
			boundaryID := makeOrder("2026-11-22T16:00:00Z")
			first, err := svc.Generate(ctx, shop, "2026-11-16")
			if err != nil {
				t.Fatal(err)
			}
			if first.OrderCount != 2 || first.PaidGoodsFen != 2000 || first.CommissionFen != 200 || first.CutoffAt != time.Date(2026, 11, 22, 16, 0, 0, 0, time.UTC).UnixMilli() {
				t.Fatalf("wrong cutoff or basis %+v", first)
			}
			again, err := svc.Generate(ctx, shop, "2026-11-16")
			if err != nil || again.ID != first.ID {
				t.Fatalf("replay %+v %v", again, err)
			}
			if _, err = dao.Shop.Ctx(ctx).Where(do.Shop{Id: shop}).Delete(); err != nil {
				t.Fatal(err)
			}
			second, err := svc.Generate(ctx, shop, "2026-11-23")
			if err != nil {
				t.Fatal(err)
			}
			if second.OrderCount != 1 || second.CommissionFen != 100 {
				t.Fatalf("cross-week duplicate or deleted shop loss %+v", second)
			}
			detail, err := svc.Detail(ctx, second.ID, 1, 20, true)
			if err != nil || detail.Total != 1 || detail.Items[0].OrderID != boundaryID || detail.Items[0].OrderNo == "" {
				t.Fatalf("boundary %+v %v", detail, err)
			}
			no, err := dao.Order.Ctx(ctx).Fields("order_no").Where(do.Order{Id: boundaryID, ShopId: shop}).Value()
			if err != nil || detail.Items[0].OrderNo != no.String() {
				t.Fatalf("statement order number differs from immutable order: %+v %v", detail.Items[0], err)
			}
			paged, err := svc.Detail(ctx, first.ID, 1, 1, true)
			if err != nil || len(paged.Items) != 1 || paged.Total != 2 || paged.Items[0].OrderNo == "" {
				t.Fatalf("detail pagination %+v %v", paged, err)
			}
			actor.shop = shop + 1
			if _, err := svc.Detail(ctx, first.ID, 1, 20, true); err == nil {
				t.Fatal("another shop read statement order numbers")
			}
			actor.shop = shop
			if err = svc.MarkPaid(ctx, first.ID, 99, "bank-reference"); err == nil {
				t.Fatal("stale payout accepted")
			}
			if err = svc.MarkPaid(ctx, first.ID, 0, ""); err == nil {
				t.Fatal("payout without reference accepted")
			}
			proof := strings.Repeat("凭证", 64)
			if err = svc.MarkPaid(ctx, first.ID, 0, proof+"超"); err == nil {
				t.Fatal("accepted more than 128 characters")
			}
			if err = svc.MarkPaid(ctx, first.ID, 0, proof); err != nil {
				t.Fatal(err)
			}
			if err = svc.MarkPaid(ctx, first.ID, 0, proof); err != nil {
				t.Fatal("idempotent payout failed", err)
			}
			paid, err := svc.Detail(ctx, first.ID, 1, 20, true)
			if err != nil || paid.Statement.PaymentReference != proof {
				t.Fatalf("full Chinese proof was not retained: %+v %v", paid, err)
			}
			if err = svc.MarkPaid(ctx, first.ID, 0, "other-reference"); err == nil {
				t.Fatal("contradictory payout replay accepted")
			}
			actor.shop = shop + 100000
			if _, err = svc.Detail(ctx, first.ID, 1, 20, true); err == nil {
				t.Fatal("merchant cross-shop statement leaked")
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
