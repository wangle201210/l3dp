// This file applies bounded GET filters and scoped grouped counts; state shortcuts share every filter except the selected state itself.

package ordering

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// orderStates is the persisted dictionary vocabulary in commercial progression order, including terminal branches.
var orderStates = []domain.Status{domain.PendingPayment, domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment, domain.Shipped, domain.Completed, domain.Cancelled, domain.Refunding, domain.Refunded}

// validateQuery rejects malformed ranges before database work; concrete dates remain Unix milliseconds at the API boundary.
func validateQuery(q Query) error {
	if len(q.Keyword) > 128 || q.ShopID < 0 || q.CustomerID < 0 || q.FactoryID < 0 || q.CreatedFrom < 0 || q.CreatedTo < 0 || q.CreatedFrom > 253402300799999 || q.CreatedTo > 253402300799999 || len(q.ProcessCodes) > 20 {
		return domain.Invalid()
	}
	if q.CreatedFrom > 0 && q.CreatedTo > 0 && q.CreatedFrom >= q.CreatedTo {
		return domain.Invalid()
	}
	if q.Status != "" {
		found := false
		for _, state := range orderStates {
			if string(state) == q.Status {
				found = true
				break
			}
		}
		if !found {
			return domain.Invalid()
		}
	}
	for _, code := range q.ProcessCodes {
		if strings.TrimSpace(code) == "" || len(code) > 32 {
			return domain.Invalid()
		}
	}
	return nil
}

// filterOrders uses the immutable indexed process_code snapshot through one subquery, without looking up current material records.
func filterOrders(ctx context.Context, m *gdb.Model, q Query, withStatus bool) *gdb.Model {
	if q.Keyword != "" {
		m = m.WhereLike("order_no", "%"+strings.TrimSpace(q.Keyword)+"%")
	}
	if q.ShopID > 0 {
		m = m.Where(do.Order{ShopId: q.ShopID})
	}
	if q.CustomerID > 0 {
		m = m.Where(do.Order{CustomerId: q.CustomerID})
	}
	if q.FactoryID > 0 {
		m = m.Where(do.Order{FactoryId: q.FactoryID})
	}
	if q.CreatedFrom > 0 {
		m = m.WhereGTE("created_at", time.UnixMilli(q.CreatedFrom).UTC())
	}
	if q.CreatedTo > 0 {
		m = m.WhereLT("created_at", time.UnixMilli(q.CreatedTo).UTC())
	}
	if len(q.ProcessCodes) > 0 {
		m = m.WhereIn("id", dao.OrderItem.Ctx(ctx).Fields("order_id").WhereIn("process_code", q.ProcessCodes))
	}
	if withStatus && q.Status != "" {
		m = m.Where(do.Order{Status: q.Status})
	}
	return m
}

// countStatuses performs one group query over the authorized filtered set, including explicit zero buckets for stable UI controls.
func countStatuses(m *gdb.Model) ([]StatusCount, int64, error) {
	var rows []struct {
		Status string `orm:"status"`
		Total  int64  `orm:"total"`
	}
	if err := m.Clone().Fields("status", "COUNT(*) AS total").Group("status").Scan(&rows); err != nil {
		return nil, 0, domain.Database(err)
	}
	byStatus := make(map[string]int64, len(rows))
	var total int64
	for _, row := range rows {
		byStatus[row.Status] = row.Total
		total += row.Total
	}
	counts := make([]StatusCount, 0, len(orderStates))
	for _, state := range orderStates {
		counts = append(counts, StatusCount{Status: string(state), Count: byStatus[string(state)]})
	}
	return counts, total, nil
}
