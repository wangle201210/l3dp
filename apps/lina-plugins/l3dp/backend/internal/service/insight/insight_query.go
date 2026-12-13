// This file performs eight fixed-size database reads; no query count grows with days, orders or process groups.

package insight

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// Platform authorizes the dashboard before evaluating any totals.
func (s *serviceImpl) Platform(ctx context.Context) (PlatformDashboard, error) {
	if _, err := s.access.Operator(ctx, "l3dp:dashboard:read"); err != nil {
		return PlatformDashboard{}, err
	}
	out, err := s.snapshot(ctx, 0, time.Now())
	return PlatformDashboard{Snapshot: out}, err
}

// Shop derives its immutable SQL scope from the current actor, never a query parameter.
func (s *serviceImpl) Shop(ctx context.Context) (ShopDashboard, error) {
	id, err := s.access.Shop(ctx)
	if err != nil {
		return ShopDashboard{}, err
	}
	if id <= 0 {
		return ShopDashboard{}, domain.Denied()
	}
	out, err := s.snapshot(ctx, id, time.Now())
	return ShopDashboard{ShopID: id, Snapshot: out}, err
}

// orderScope is reused on root and joined order aliases before each read.
func orderScope(model *gdb.Model, shop int64) *gdb.Model {
	if shop > 0 {
		return model.Where("o.shop_id", shop)
	}
	return model
}

// windows returns exactly seven local-midnight intervals, including the current partial day.
func (s *serviceImpl) windows(now time.Time) []time.Time {
	local := now.In(s.zone)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.zone)
	days := make([]time.Time, 8)
	for i := range days {
		days[i] = midnight.AddDate(0, 0, i-6)
	}
	days[7] = now
	return days
}

// daySums uses only server-generated timestamps and fixed internal columns/aliases.
// SQL CASE/SUM stays portable and avoids date/timezone database functions or per-day queries.
func daySums(days []time.Time, column, value, key string) []string {
	fields := make([]string, 0, 7)
	for i := range 7 {
		start, end := days[i].UTC().Format(time.RFC3339Nano), days[i+1].UTC().Format(time.RFC3339Nano)
		fields = append(fields, fmt.Sprintf("COALESCE(SUM(CASE WHEN %s >= '%s' AND %s < '%s' THEN %s ELSE 0 END),0) AS d%d_%s", column, start, column, end, value, i, key))
	}
	return fields
}

// number preserves exact database numeric sums and refuses overflow instead of truncating money.
func number(record gdb.Record, key string) (int64, error) {
	value := record[key]
	if value == nil {
		return 0, nil
	}
	out, err := strconv.ParseInt(value.String(), 10, 64)
	if err != nil || out < 0 {
		return 0, domain.Invalid()
	}
	return out, nil
}

// plus rejects aggregate overflow even when individual daily buckets fit integer fen.
func plus(a, b int64) (int64, error) {
	if b > math.MaxInt64-a {
		return 0, domain.Invalid()
	}
	return a + b, nil
}

// snapshot reads order creation, receipt, refund, queues, payout, recent and process facts with fixed bounds.
func (s *serviceImpl) snapshot(ctx context.Context, shop int64, now time.Time) (Snapshot, error) {
	days := s.windows(now)
	out := Snapshot{GeneratedAt: now.UnixMilli(), TimeZone: s.zone.String(), Daily: make([]Day, 7), RecentOrders: []RecentOrder{}, Processes: []ProcessShare{}}
	for i := range out.Daily {
		out.Daily[i].Date = days[i].Format(time.DateOnly)
	}
	created, err := orderScope(dao.Order.Ctx(ctx).As("o"), shop).WhereGTE("o.created_at", days[0]).WhereLT("o.created_at", now).Fields(strings.Join(daySums(days, "o.created_at", "1", "orders"), ",")).One()
	if err != nil {
		return Snapshot{}, domain.Database(err)
	}
	received, err := orderScope(dao.Payment.Ctx(ctx).As("p").InnerJoin(dao.Order.Table()+" o", "o.id = p.order_id"), shop).Where("p.status", domain.Success).WhereGTE("p.paid_at", days[0]).WhereLT("p.paid_at", now).Fields(strings.Join(daySums(days, "p.paid_at", "p.amount_fen", "received"), ",")).One()
	if err != nil {
		return Snapshot{}, domain.Database(err)
	}
	// Order.paid_at records the single commercially accepted payment. Later receipts remain cash facts
	// but must not duplicate goods/commission or move them into the later receipt's calendar day.
	commercialFields := append(daySums(days, "o.paid_at", "o.paid_goods_amount_fen", "goods"), daySums(days, "o.paid_at", "o.commission_amount_fen", "commission")...)
	commercial, err := orderScope(dao.Order.Ctx(ctx).As("o"), shop).WhereGTE("o.paid_at", days[0]).WhereLT("o.paid_at", now).Fields(strings.Join(commercialFields, ",")).One()
	if err != nil {
		return Snapshot{}, domain.Database(err)
	}
	refunded, err := orderScope(dao.Refund.Ctx(ctx).As("r").InnerJoin(dao.Order.Table()+" o", "o.id = r.order_id"), shop).Where("r.status", domain.Success).WhereGTE("r.refunded_at", days[0]).WhereLT("r.refunded_at", now).Fields(strings.Join(daySums(days, "r.refunded_at", "r.amount_fen", "refund"), ",")).One()
	if err != nil {
		return Snapshot{}, domain.Database(err)
	}
	for i := range out.Daily {
		metrics := &out.Daily[i].Metrics
		values := []struct {
			record gdb.Record
			key    string
			target *int64
		}{{created, "orders", &metrics.OrderCount}, {received, "received", &metrics.ReceivedFen}, {commercial, "goods", &metrics.PaidGoodsFen}, {commercial, "commission", &metrics.CommissionFen}, {refunded, "refund", &metrics.RefundedFen}}
		for _, value := range values {
			n, err := number(value.record, fmt.Sprintf("d%d_%s", i, value.key))
			if err != nil {
				return Snapshot{}, err
			}
			*value.target = n
		}
		totals := []struct {
			target *int64
			value  int64
		}{{&out.Last7Days.OrderCount, metrics.OrderCount}, {&out.Last7Days.ReceivedFen, metrics.ReceivedFen}, {&out.Last7Days.PaidGoodsFen, metrics.PaidGoodsFen}, {&out.Last7Days.CommissionFen, metrics.CommissionFen}, {&out.Last7Days.RefundedFen, metrics.RefundedFen}}
		for _, total := range totals {
			n, err := plus(*total.target, total.value)
			if err != nil {
				return Snapshot{}, err
			}
			*total.target = n
		}
	}
	out.Today = out.Daily[6].Metrics
	if err := s.current(ctx, shop, &out); err != nil {
		return Snapshot{}, err
	}
	if err := s.processes(ctx, shop, days[0], now, &out); err != nil {
		return Snapshot{}, err
	}
	return out, nil
}

// current keeps current queue counts independent from the recent activity window.
func (s *serviceImpl) current(ctx context.Context, shop int64, out *Snapshot) error {
	var states []struct {
		Status string
		Count  int64
	}
	if err := orderScope(dao.Order.Ctx(ctx).As("o"), shop).WhereIn("o.status", []domain.Status{domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment, domain.Shipped}).Fields("o.status", "COUNT(*) AS count").Group("o.status").Scan(&states); err != nil {
		return domain.Database(err)
	}
	for _, row := range states {
		switch domain.Status(row.Status) {
		case domain.PendingReview:
			out.Pending.Review = row.Count
		case domain.PendingProduction:
			out.Pending.Production = row.Count
		case domain.Producing:
			out.Pending.Producing = row.Count
		case domain.PendingShipment:
			out.Pending.Shipment = row.Count
		case domain.Shipped:
			out.Pending.Completion = row.Count
		}
	}
	settlement := dao.Settlement.Ctx(ctx).WhereIn(dao.Settlement.Columns().Status, []domain.Status{domain.Generated, domain.Confirmed})
	if shop > 0 {
		settlement = settlement.Where(do.Settlement{ShopId: shop})
	}
	payout, err := settlement.Fields("COUNT(*) AS count", "COALESCE(SUM(commission_amount_fen),0) AS amount").One()
	if err != nil {
		return domain.Database(err)
	}
	out.Pending.Payout, err = number(payout, "count")
	if err != nil {
		return err
	}
	out.Pending.PayoutFen, err = number(payout, "amount")
	if err != nil {
		return err
	}
	var recent []struct {
		Id             int64
		OrderNo        string
		Status         string
		TotalAmountFen int64
		CreatedAt      *time.Time
	}
	if err := orderScope(dao.Order.Ctx(ctx).As("o"), shop).Fields("o.id", "o.order_no", "o.status", "o.total_amount_fen", "o.created_at").OrderDesc("o.created_at").OrderDesc("o.id").Limit(8).Scan(&recent); err != nil {
		return domain.Database(err)
	}
	for _, row := range recent {
		out.RecentOrders = append(out.RecentOrders, RecentOrder{ID: row.Id, Number: row.OrderNo, Status: row.Status, TotalFen: row.TotalAmountFen, CreatedAt: domain.Milli(row.CreatedAt)})
	}
	return nil
}

// processes groups closed-deal order lines by their immutable process snapshot, retaining bounded top twenty plus other.
// A closed deal is an order whose payment was accepted in the window and that is not being or has been refunded;
// unpaid, expired and cancelled orders never have paid_at. The partial paid_at index bounds the scan to the window.
func (s *serviceImpl) processes(ctx context.Context, shop int64, start, end time.Time, out *Snapshot) error {
	base := orderScope(dao.OrderItem.Ctx(ctx).As("i").InnerJoin(dao.Order.Table()+" o", "o.id = i.order_id"), shop).
		WhereGTE("o.paid_at", start).WhereLT("o.paid_at", end).WhereNotIn("o.status", []domain.Status{domain.Refunding, domain.Refunded})
	var rows []struct {
		ProcessCode string
		ItemCount   string
		Quantity    string
		AllItems    string
	}
	// Count all groups before LIMIT in the same snapshot, including during a concurrent refund.
	if err := base.Fields("i.process_code", "COUNT(*) AS item_count", "COALESCE(SUM(i.quantity),0) AS quantity", "SUM(COUNT(*)) OVER () AS all_items").
		Group("i.process_code").OrderDesc("item_count").OrderAsc("i.process_code").Limit(20).Scan(&rows); err != nil {
		return domain.Database(err)
	}
	if len(rows) == 0 {
		return nil
	}
	total, err := strconv.ParseInt(rows[0].AllItems, 10, 64)
	if err != nil {
		return domain.Invalid()
	}
	var used int64
	for _, row := range rows {
		count, err := strconv.ParseInt(row.ItemCount, 10, 64)
		if err != nil {
			return domain.Invalid()
		}
		quantity, err := strconv.ParseInt(row.Quantity, 10, 64)
		if err != nil {
			return domain.Invalid()
		}
		used, err = plus(used, count)
		if err != nil {
			return err
		}
		out.Processes = append(out.Processes, ProcessShare{Code: row.ProcessCode, ItemCount: count, Quantity: quantity})
	}
	out.OtherProcessItems = total - used
	return nil
}
