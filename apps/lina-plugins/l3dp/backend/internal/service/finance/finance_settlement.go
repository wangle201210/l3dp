// This file implements transactional natural-week merchant statements and proof-backed payout updates.

package finance

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// week validates the closed natural week and computes the UTC cutoff from Shanghai midnight.
func (s *serviceImpl) week(start string, now time.Time) (time.Time, time.Time, error) {
	local := now.In(s.zone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.zone)
	current := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	if start == "" {
		return current.AddDate(0, 0, -7), current, nil
	}
	a, err := time.ParseInLocation(time.DateOnly, start, s.zone)
	if err != nil || a.Weekday() != time.Monday || a.AddDate(0, 0, 7).After(current) {
		return time.Time{}, time.Time{}, domain.Invalid()
	}
	return a, a.AddDate(0, 0, 7), nil
}

// Generate authorizes the platform request; the worker uses generate directly under host-owned system execution.
func (s *serviceImpl) Generate(ctx context.Context, shopID int64, start string) (Statement, error) {
	if _, err := s.access.Operator(ctx, "l3dp:finance:write"); err != nil {
		return Statement{}, err
	}
	return s.generate(ctx, shopID, start, false)
}

// generate serializes one merchant so competing periods cannot reserve the same order twice.
// Automatic recovery requires orders; a stale candidate returns a zero statement without creating an empty record.
func (s *serviceImpl) generate(ctx context.Context, shopID int64, start string, requireOrders bool) (Statement, error) {
	a, b, err := s.week(start, time.Now())
	if err != nil {
		return Statement{}, err
	}
	var out Statement
	err = dao.Shop.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var shop *entity.Shop
		if err := dao.Shop.Ctx(ctx).Unscoped().Where(do.Shop{Id: shopID}).LockUpdate().Scan(&shop); err != nil {
			return domain.Database(err)
		}
		if shop == nil {
			return domain.NotFound()
		}
		var existing *entity.Settlement
		key := do.Settlement{ShopId: shopID, PeriodStart: a.Format(time.DateOnly), PeriodEnd: b.Format(time.DateOnly)}
		if err := dao.Settlement.Ctx(ctx).Where(key).Scan(&existing); err != nil {
			return domain.Database(err)
		}
		if existing != nil {
			out = projection(existing)
			return nil
		}
		if requireOrders {
			eligible, err := unsettledOrders(ctx, shopID, b.UTC()).Exist()
			if err != nil {
				return domain.Database(err)
			}
			if !eligible {
				return nil
			}
		}
		number, err := domain.Number("S")
		if err != nil {
			return err
		}
		cutoff := b.UTC()
		id, err := dao.Settlement.Ctx(ctx).Data(do.Settlement{SettlementNo: number, ShopId: shopID, PeriodStart: a.Format(time.DateOnly), PeriodEnd: b.Format(time.DateOnly), CutoffAt: &cutoff, OrderCount: 0, GoodsAmountFen: 0, CommissionAmountFen: 0, PayeeSnapshot: shop.PayeeSnapshot, Status: domain.Generated}).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		var count int
		var goods, commission int64
		for {
			var rows []*entity.Order
			m := unsettledOrders(ctx, shopID, cutoff).Fields("id", "completed_at", "paid_goods_amount_fen", "commission_rate_bps", "commission_amount_fen").LockUpdate().OrderAsc("completed_at").OrderAsc("id").Limit(200)
			if err := m.Scan(&rows); err != nil {
				return domain.Database(err)
			}
			if len(rows) == 0 {
				break
			}
			batch := make([]do.SettlementItem, 0, len(rows))
			ids := make([]int64, 0, len(rows))
			for _, r := range rows {
				if r.CompletedAt == nil || r.PaidGoodsAmountFen > math.MaxInt64-goods || r.CommissionAmountFen > math.MaxInt64-commission {
					return domain.Invalid()
				}
				goods += r.PaidGoodsAmountFen
				commission += r.CommissionAmountFen
				count++
				ids = append(ids, r.Id)
				batch = append(batch, do.SettlementItem{SettlementId: id, ShopId: shopID, OrderId: r.Id, OrderCompletedAt: r.CompletedAt, PaidGoodsAmountFen: r.PaidGoodsAmountFen, CommissionRateBps: r.CommissionRateBps, CommissionAmountFen: r.CommissionAmountFen})
			}
			if _, err := dao.SettlementItem.Ctx(ctx).Data(batch).Batch(200).Insert(); err != nil {
				return domain.Database(err)
			}
			// The reservation marker and immutable money rows commit or roll back together.
			result, err := dao.Order.Ctx(ctx).Where(do.Order{ShopId: shopID, Status: domain.Completed}).WhereNull("settlement_id").WhereNotExists(blockingClaims(ctx, cutoff)).WhereIn("id", ids).Data(do.Order{SettlementId: id}).Update()
			if err != nil {
				return domain.Database(err)
			}
			changed, err := result.RowsAffected()
			if err != nil {
				return domain.Database(err)
			}
			if changed != int64(len(ids)) {
				return domain.Conflict()
			}
		}
		if _, err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: id}).Data(do.Settlement{OrderCount: count, GoodsAmountFen: goods, CommissionAmountFen: commission}).Update(); err != nil {
			return domain.Database(err)
		}
		out = Statement{ID: id, Number: number, ShopID: shopID, PeriodStart: a.Format(time.DateOnly), PeriodEnd: b.Format(time.DateOnly), CutoffAt: cutoff.UnixMilli(), OrderCount: count, PaidGoodsFen: goods, CommissionFen: commission, Status: string(domain.Generated), Payee: json.RawMessage(shop.PayeeSnapshot)}
		return nil
	})
	return out, err
}

// blockingClaims requires every reprint to have closed before the exclusive period end.
// Recheck the same cutoff after locking so late decisions cannot backdate a settlement.
func blockingClaims(ctx context.Context, cutoff time.Time) *gdb.Model {
	return dao.ServiceTicket.Ctx(ctx).Fields("id").Where("order_id = "+dao.Order.Table()+".id").
		Where(do.ServiceTicket{AfterSaleType: domain.AfterSaleReprint}).
		Where("(status <> ? OR closed_at IS NULL OR closed_at >= ?)", domain.Closed, cutoff)
}

// settlementCandidates first narrows by the partial order indexes. A pre-marker settlement
// item is still authoritative, even when an imported order lacks its reservation pointer.
func settlementCandidates(ctx context.Context, cutoff time.Time) *gdb.Model {
	reserved := dao.SettlementItem.Ctx(ctx).Fields("order_id").Where("order_id = " + dao.Order.Table() + ".id")
	return dao.Order.Ctx(ctx).Where(do.Order{Status: domain.Completed}).WhereNull("settlement_id").
		WhereNotNull("shop_id").WhereLT("completed_at", cutoff).WhereLTE("delivered_at", cutoff.Add(-domain.AfterSaleWindow)).
		WhereNotExists(blockingClaims(ctx, cutoff)).WhereNotExists(reserved)
}

// unsettledOrders keeps the locked eligibility check and reservation batches on the same cutoff and unique-reservation predicate.
func unsettledOrders(ctx context.Context, shopID int64, cutoff time.Time) *gdb.Model {
	return settlementCandidates(ctx, cutoff).Where(do.Order{ShopId: shopID})
}

// GenerateClosedWeek recovers eligible merchants without this closed week's statement; existing statements remain immutable.
func (s *serviceImpl) GenerateClosedWeek(ctx context.Context) error {
	start, end, err := s.week("", time.Now())
	if err != nil {
		return err
	}
	periodStart, periodEnd := start.Format(time.DateOnly), end.Format(time.DateOnly)
	var cursor int64
	for {
		var shops []*entity.Shop
		// The partial index contains only unreserved completed orders, independent of settled history size.
		eligible := settlementCandidates(ctx, end.UTC()).Fields("shop_id")
		existing := dao.Settlement.Ctx(ctx).Fields("shop_id").Where(do.Settlement{PeriodStart: periodStart, PeriodEnd: periodEnd})
		if err := dao.Shop.Ctx(ctx).Unscoped().Fields("id").WhereGT("id", cursor).WhereIn("id", eligible).WhereNotIn("id", existing).OrderAsc("id").Limit(100).Scan(&shops); err != nil {
			return domain.Database(err)
		}
		if len(shops) == 0 {
			return nil
		}
		for _, shop := range shops {
			if _, err := s.generate(ctx, shop.Id, periodStart, true); err != nil {
				return err
			}
			cursor = shop.Id
		}
	}
}

// projection formats only date-only fields as strings; concrete timestamps are numeric milliseconds.
func projection(r *entity.Settlement) Statement {
	return Statement{ID: r.Id, Number: r.SettlementNo, ShopID: r.ShopId, PeriodStart: r.PeriodStart.Format(time.DateOnly), PeriodEnd: r.PeriodEnd.Format(time.DateOnly), CutoffAt: domain.Milli(r.CutoffAt), OrderCount: r.OrderCount, PaidGoodsFen: r.GoodsAmountFen, CommissionFen: r.CommissionAmountFen, Status: r.Status, Payee: json.RawMessage(r.PayeeSnapshot), PaidAt: domain.Milli(r.PaidAt), PaymentReference: r.PaymentReference, Version: r.Version}
}

// visible injects merchant ownership before count, page, detail or write queries.
func (s *serviceImpl) visible(ctx context.Context, merchant bool) (*gdb.Model, error) {
	m := dao.Settlement.Ctx(ctx)
	if merchant {
		id, err := s.access.Shop(ctx)
		if err != nil {
			return nil, err
		}
		return m.Where(do.Settlement{ShopId: id}), nil
	}
	if _, err := s.access.Operator(ctx, "l3dp:finance:read"); err != nil {
		return nil, err
	}
	return m, nil
}

// List requires a bounded page and never exposes another shop's payout details.
func (s *serviceImpl) List(ctx context.Context, page, size int, merchant bool) (Page, error) {
	m, err := s.visible(ctx, merchant)
	if err != nil {
		return Page{}, err
	}
	var rows []*entity.Settlement
	total, err := m.Count()
	if err != nil {
		return Page{}, domain.Database(err)
	}
	if err = m.Page(max(page, 1), min(max(size, 1), 100)).OrderDesc("id").Scan(&rows); err != nil {
		return Page{}, domain.Database(err)
	}
	items := make([]Statement, 0, len(rows))
	for _, r := range rows {
		items = append(items, projection(r))
	}
	return Page{Items: items, Total: total}, nil
}

// Detail uses four fixed queries: authorized statement, item count, item page and scoped order-number batch.
func (s *serviceImpl) Detail(ctx context.Context, id int64, page, size int, merchant bool) (Detail, error) {
	m, err := s.visible(ctx, merchant)
	if err != nil {
		return Detail{}, err
	}
	var r *entity.Settlement
	if err = m.Where(do.Settlement{Id: id}).Scan(&r); err != nil {
		return Detail{}, domain.Database(err)
	}
	if r == nil {
		return Detail{}, domain.NotFound()
	}
	var rows []*entity.SettlementItem
	itemsQuery := dao.SettlementItem.Ctx(ctx).Where(do.SettlementItem{SettlementId: id, ShopId: r.ShopId})
	total, err := itemsQuery.Count()
	if err != nil {
		return Detail{}, domain.Database(err)
	}
	if err = itemsQuery.OrderAsc("id").Page(max(page, 1), min(max(size, 1), 100)).Scan(&rows); err != nil {
		return Detail{}, domain.Database(err)
	}
	orderIDs := make([]int64, 0, len(rows))
	for _, v := range rows {
		orderIDs = append(orderIDs, v.OrderId)
	}
	orderNumbers := make(map[int64]string, len(rows))
	if len(orderIDs) > 0 {
		var orders []struct {
			ID      int64
			OrderNo string
		}
		// The authorized statement's shop remains part of the lookup, even when reading historical orders.
		if err := dao.Order.Ctx(ctx).Fields("id,order_no").WhereIn("id", orderIDs).Where(do.Order{ShopId: r.ShopId}).Scan(&orders); err != nil {
			return Detail{}, domain.Database(err)
		}
		for _, order := range orders {
			orderNumbers[order.ID] = order.OrderNo
		}
	}
	items := make([]Item, 0, len(rows))
	for _, v := range rows {
		items = append(items, Item{OrderID: v.OrderId, OrderNo: orderNumbers[v.OrderId], CompletedAt: domain.Milli(v.OrderCompletedAt), PaidGoodsFen: v.PaidGoodsAmountFen, RateBps: v.CommissionRateBps, CommissionFen: v.CommissionAmountFen})
	}
	return Detail{Statement: projection(r), Items: items, Total: total}, nil
}

// Confirm is a merchant-only acknowledgement and never implies money has been paid.
func (s *serviceImpl) Confirm(ctx context.Context, id int64) error {
	shop, err := s.access.Shop(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	return dao.Settlement.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var r *entity.Settlement
		if err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: id, ShopId: shop}).LockUpdate().Scan(&r); err != nil {
			return domain.Database(err)
		}
		if r == nil {
			return domain.NotFound()
		}
		if r.Status == string(domain.Confirmed) || r.Status == string(domain.Paid) {
			return nil
		}
		if r.Status != string(domain.Generated) {
			return domain.Conflict()
		}
		if _, err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: id, Version: r.Version}).Data(do.Settlement{Status: domain.Confirmed, ConfirmedAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}

// MarkPaid preserves real payout references and refuses stale versions or contradictory replay.
func (s *serviceImpl) MarkPaid(ctx context.Context, id int64, version int, reference string) error {
	u, err := s.access.Operator(ctx, "l3dp:finance:pay")
	if err != nil {
		return err
	}
	reference = strings.TrimSpace(reference)
	if reference == "" || !utf8.ValidString(reference) || utf8.RuneCountInString(reference) > 128 {
		return domain.Invalid()
	}
	return dao.Settlement.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var r *entity.Settlement
		if err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: id}).LockUpdate().Scan(&r); err != nil {
			return domain.Database(err)
		}
		if r == nil {
			return domain.NotFound()
		}
		if r.Status == string(domain.Paid) {
			if r.PaymentReference == reference {
				return nil
			}
			return domain.Conflict()
		}
		if r.Version != version {
			return domain.Conflict()
		}
		var sums struct {
			Count      int   `orm:"row_count"`
			Goods      int64 `orm:"goods"`
			Commission int64 `orm:"commission"`
		}
		if err := dao.SettlementItem.Ctx(ctx).Where(do.SettlementItem{SettlementId: id}).Fields("COUNT(*) AS row_count", "COALESCE(SUM(paid_goods_amount_fen),0) AS goods", "COALESCE(SUM(commission_amount_fen),0) AS commission").Scan(&sums); err != nil {
			return domain.Database(err)
		}
		if sums.Count != r.OrderCount || sums.Goods != r.GoodsAmountFen || sums.Commission != r.CommissionAmountFen {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		if _, err := dao.Settlement.Ctx(ctx).Where(do.Settlement{Id: id, Version: version}).Data(do.Settlement{Status: domain.Paid, PaidAt: &now, PaidBy: u, PaymentReference: reference, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
