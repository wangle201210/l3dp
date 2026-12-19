// This file verifies persisted closed-week recovery skips completed merchants and empty statements while retaining cutoff and commission boundaries.

package finance

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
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
				delivered := completed.Add(-domain.AfterSaleWindow)
				id, err := dao.Order.Ctx(ctx).Data(do.Order{DeliveredAt: &delivered, OrderNo: code, CustomerId: customer, ShopId: shopID, FactoryId: factory, AssignedAt: &completed, ProductionStartedAt: &completed, ProductionFinishedAt: &completed, Status: domain.Completed, ReviewStatus: domain.ReviewApproved, ReviewedBy: "test", ReviewedAt: &completed, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, ShippingAmountFen: 800, RushAmountFen: 1500, TotalAmountFen: 3300, PaidAmountFen: 3300, PaidGoodsAmountFen: 1000, CommissionRateBps: 1000, CommissionAmountFen: 100, PaidAt: &completed, CompletedAt: &completed, IdempotencyKey: code, RequestHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}).InsertAndGetId()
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
			// Reproduce a settled order imported without its settlement_id. Its original
			// statement and item must survive and must not block a later order for this shop.
			legacy := makeOrder(pendingShop, cutoff.AddDate(0, 0, -28))
			originalStatement, err := svc.Generate(ctx, pendingShop, start.AddDate(0, 0, -14).Format(time.DateOnly))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: legacy}).Data(do.Order{SettlementId: gdb.Raw("NULL")}).Update(); err != nil {
				t.Fatal(err)
			}
			if eligible, err := settlementCandidates(ctx, cutoff.UTC()).Where(do.Order{Id: legacy}).Exist(); err != nil || eligible {
				t.Fatalf("legacy settlement was selected again: %v %v", eligible, err)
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
			if kept, err := dao.SettlementItem.Ctx(ctx).Where(do.SettlementItem{OrderId: legacy, SettlementId: originalStatement.ID}).Count(); err != nil || kept != 1 {
				t.Fatalf("lost original settlement item: %d %v", kept, err)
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
			for _, item := range rows {
				var order *entity.Order
				if err := dao.Order.Ctx(ctx).Where(do.Order{Id: item.OrderId}).Scan(&order); err != nil || order == nil || order.SettlementId != recovered.Id {
					t.Fatalf("reserved item lost atomic order marker: %+v order=%+v err=%v", item, order, err)
				}
			}
			if remaining, err := unsettledOrders(ctx, pendingShop, cutoff.UTC()).Count(); err != nil || remaining != 0 {
				t.Fatalf("settled history re-entered the candidate set: count=%d err=%v", remaining, err)
			}
			// Keep one real eligible row while settled history grows; current statements stay immutable.
			makeOrder(pendingShop, cutoff.Add(-2*time.Hour))
			// Populate settled history with legal snapshots; candidate plans must use the small partial indexes.
			query := `INSERT INTO plugin_l3dp_order (order_no,customer_id,shop_id,factory_id,assigned_at,production_started_at,production_finished_at,status,review_status,reviewed_by,reviewed_at,receiver_snapshot,goods_amount_fen,shipping_amount_fen,rush_amount_fen,total_amount_fen,paid_amount_fen,paid_goods_amount_fen,commission_rate_bps,commission_amount_fen,paid_at,completed_at,idempotency_key,request_hash,settlement_id)
SELECT 'PH'||n.i||o.order_no,o.customer_id,o.shop_id,o.factory_id,o.assigned_at,o.production_started_at,o.production_finished_at,o.status,o.review_status,o.reviewed_by,o.reviewed_at,o.receiver_snapshot,o.goods_amount_fen,o.shipping_amount_fen,o.rush_amount_fen,o.total_amount_fen,o.paid_amount_fen,o.paid_goods_amount_fen,o.commission_rate_bps,o.commission_amount_fen,o.paid_at,o.completed_at,'PH'||n.i||o.idempotency_key,o.request_hash,o.settlement_id FROM plugin_l3dp_order o CROSS JOIN generate_series(1,30000) n(i) WHERE o.id = ?`
			if _, err := dao.Order.DB().Exec(ctx, query, history); err != nil {
				t.Fatal(err)
			}
			// This week's legitimate completed-but-not-due orders exercise the global cutoff access path.
			futureQuery := strings.Replace(query, "o.completed_at,'PH'", "?,'PH'", 1)
			futureQuery = strings.Replace(futureQuery, "'PH'", "'PF'", -1)
			futureQuery = strings.Replace(futureQuery, "o.settlement_id FROM", "NULL FROM", 1)
			if _, err := dao.Order.DB().Exec(ctx, strings.Replace(futureQuery, "generate_series(1,30000)", "generate_series(1,3000)", 1), cutoff.Add(time.Hour), history); err != nil {
				t.Fatal(err)
			}
			if _, err := dao.Order.DB().Exec(ctx, "ANALYZE plugin_l3dp_order"); err != nil {
				t.Fatal(err)
			}
			for _, planSQL := range []string{
				"EXPLAIN (ANALYZE, BUFFERS) SELECT shop_id FROM plugin_l3dp_order WHERE status='completed' AND settlement_id IS NULL AND shop_id IS NOT NULL AND completed_at < '" + cutoff.Format(time.RFC3339) + "' AND NOT EXISTS (SELECT order_id FROM plugin_l3dp_settlement_item WHERE order_id=plugin_l3dp_order.id)",
				"EXPLAIN (ANALYZE, BUFFERS) SELECT id FROM plugin_l3dp_order WHERE status='completed' AND settlement_id IS NULL AND shop_id=" + strconv.FormatInt(pendingShop, 10) + " AND completed_at < '" + cutoff.Format(time.RFC3339) + "' AND NOT EXISTS (SELECT order_id FROM plugin_l3dp_settlement_item WHERE order_id=plugin_l3dp_order.id) ORDER BY completed_at,id LIMIT 200",
			} {
				plan, err := dao.Order.DB().GetAll(ctx, planSQL)
				if err != nil {
					t.Fatal(err)
				}
				text := plan.Json()
				t.Log(text)
				if !strings.Contains(text, "idx_plugin_l3dp_order_unsettled_") {
					t.Fatalf("candidate lookup scanned settled history: %s", text)
				}
			}
			statementHistory := `INSERT INTO plugin_l3dp_settlement (settlement_no,shop_id,period_start,period_end,cutoff_at,order_count,goods_amount_fen,commission_amount_fen,payee_snapshot,status)
SELECT 'PS'||n.i||s.settlement_no,s.shop_id,s.period_start-(n.i*7),s.period_end-(n.i*7),s.cutoff_at-(n.i*INTERVAL '7 days'),0,0,0,s.payee_snapshot,s.status FROM plugin_l3dp_settlement s CROSS JOIN generate_series(1,3000) n(i) WHERE s.id=?`
			if _, err := dao.Settlement.DB().Exec(ctx, statementHistory, first.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := dao.Settlement.DB().Exec(ctx, "ANALYZE plugin_l3dp_settlement"); err != nil {
				t.Fatal(err)
			}
			periodPlan, err := dao.Settlement.DB().GetAll(ctx, "EXPLAIN (ANALYZE, BUFFERS) SELECT shop_id FROM plugin_l3dp_settlement WHERE period_start=? AND period_end=?", start.Format(time.DateOnly), cutoff.Format(time.DateOnly))
			if err != nil {
				t.Fatal(err)
			}
			t.Log(periodPlan.Json())
			if !strings.Contains(periodPlan.Json(), "idx_plugin_l3dp_settlement_period") {
				t.Fatalf("current period lookup scanned statement history: %s", periodPlan.Json())
			}
			// Later imported history cannot mutate an immutable current statement or keep re-entering its generation transaction.
			makeOrder(pendingShop, cutoff.Add(-2*time.Hour))
			if err := svc.GenerateClosedWeek(ctx); err != nil {
				t.Fatal(err)
			}
			count, err := dao.Settlement.Ctx(ctx).Where(do.Settlement{PeriodStart: start.Format(time.DateOnly)}).WhereIn("shop_id", []int64{completedShop, pendingShop, emptyShop}).Count()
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
