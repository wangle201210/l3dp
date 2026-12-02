// This file verifies persisted closed-week recovery skips completed merchants and empty statements while retaining cutoff and commission boundaries.

package finance

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// TestClosedWeekRecovery uses a rollback-only fixture to model a previous partial run followed by recovery outside the midnight minute.
func TestClosedWeekRecovery(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	svc, err := New(&financeAccess{})
	if err != nil {
		t.Fatal(err)
	}
	service := svc.(*serviceImpl)
	start, cutoff, err := service.week("", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback closed-week recovery fixture")
	err = dao.Shop.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("recover pending merchant only", func(t *testing.T) {
			makeShop := func() int64 {
				t.Helper()
				code, err := domain.Number("W")
				if err != nil {
					t.Fatal(err)
				}
				id, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: code, Name: "恢复测试店"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			var (
				completedShop = makeShop()
				pendingShop   = makeShop()
				emptyShop     = makeShop()
			)
			makeOrder := func(shopID int64, completed time.Time) int64 {
				t.Helper()
				code, err := domain.Number("R")
				if err != nil {
					t.Fatal(err)
				}
				customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: code, ShopId: shopID, BoundAt: &completed}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: code, Name: "恢复工厂", ContactName: "测试", ContactPhone: "123", Address: "测试地址"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				id, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: code, CustomerId: customer, ShopId: shopID, FactoryId: factory, AssignedAt: &completed, ProductionStartedAt: &completed, ProductionFinishedAt: &completed, Status: domain.Completed, ReviewStatus: domain.ReviewApproved, ReviewedBy: "test", ReviewedAt: &completed, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, ShippingAmountFen: 800, RushAmountFen: 1500, TotalAmountFen: 3300, PaidAmountFen: 3300, PaidGoodsAmountFen: 1000, CommissionRateBps: 1000, CommissionAmountFen: 100, PaidAt: &completed, CompletedAt: &completed, IdempotencyKey: code, RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			makeOrder(completedShop, cutoff.Add(-time.Hour))
			first, err := service.generate(ctx, completedShop, start.Format(time.DateOnly), false)
			if err != nil {
				t.Fatal(err)
			}
			history := makeOrder(pendingShop, cutoff.AddDate(0, 0, -15))
			last := makeOrder(pendingShop, cutoff.Add(-time.Millisecond))
			boundary := makeOrder(pendingShop, cutoff)
			if _, err := dao.Shop.Ctx(ctx).Where(do.Shop{Id: pendingShop}).Delete(); err != nil {
				t.Fatal(err)
			}
			if err := svc.GenerateClosedWeek(ctx); err != nil {
				t.Fatal(err)
			}
			var recovered *entity.Settlement
			if err := dao.Settlement.Ctx(ctx).Where(do.Settlement{ShopId: pendingShop, PeriodStart: start.Format(time.DateOnly)}).Scan(&recovered); err != nil || recovered == nil {
				t.Fatalf("missed closed week was not recovered: %v", err)
			}
			if recovered.OrderCount != 2 || recovered.GoodsAmountFen != 2000 || recovered.CommissionAmountFen != 200 || !recovered.CutoffAt.Equal(cutoff) {
				t.Fatalf("wrong historical/cutoff/commission recovery: %+v", recovered)
			}
			var rows []*entity.SettlementItem
			if err := dao.SettlementItem.Ctx(ctx).Where(do.SettlementItem{SettlementId: recovered.Id}).OrderAsc("order_id").Scan(&rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) != 2 || rows[0].OrderId != history || rows[1].OrderId != last {
				t.Fatalf("unexpected recovery reservations, boundary=%d rows=%+v", boundary, rows)
			}
			// Later imported history cannot mutate an immutable current statement or keep re-entering its generation transaction.
			makeOrder(pendingShop, cutoff.Add(-2*time.Hour))
			if err := svc.GenerateClosedWeek(ctx); err != nil {
				t.Fatal(err)
			}
			count, err := dao.Settlement.Ctx(ctx).WhereIn("shop_id", []int64{completedShop, pendingShop, emptyShop}).Count()
			if err != nil || count != 2 {
				t.Fatalf("recovery duplicated statements or generated an empty one: count=%d error=%v", count, err)
			}
			var previous *entity.Settlement
			if err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: first.ID}).Scan(&previous); err != nil || previous == nil || previous.OrderCount != 1 || previous.GoodsAmountFen != 1000 || previous.Version != 0 {
				t.Fatalf("previously completed merchant changed: %+v error=%v", previous, err)
			}
			if err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: recovered.Id}).Scan(&recovered); err != nil || recovered.OrderCount != 2 || recovered.GoodsAmountFen != 2000 {
				t.Fatalf("repeated recovery mutated a frozen statement: %+v error=%v", recovered, err)
			}
			// Interleave candidate discovery with another closed period reserving its only order first.
			raceShop := makeShop()
			makeOrder(raceShop, cutoff.AddDate(0, 0, -22))
			candidate, err := unsettledOrders(ctx, raceShop, cutoff.UTC()).Exist()
			if err != nil || !candidate {
				t.Fatalf("missing initial recovery candidate: eligible=%v error=%v", candidate, err)
			}
			prior, err := svc.Generate(ctx, raceShop, start.AddDate(0, 0, -7).Format(time.DateOnly))
			if err != nil || prior.OrderCount != 1 {
				t.Fatalf("competing earlier period did not reserve history: %+v error=%v", prior, err)
			}
			skipped, err := service.generate(ctx, raceShop, start.Format(time.DateOnly), true)
			if err != nil || skipped.ID != 0 {
				t.Fatalf("stale candidate created an empty automatic statement: %+v error=%v", skipped, err)
			}
			count, err = dao.Settlement.Ctx(ctx).Where(do.Settlement{ShopId: raceShop}).Count()
			if err != nil || count != 1 {
				t.Fatalf("stale candidate duplicated statement: count=%d error=%v", count, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
