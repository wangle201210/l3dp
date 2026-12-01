// This file enriches only the requested customer/factory page with set queries and one host-user batch.

package catalog

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
)

// factoryLoad is an aggregate of current assignments, never a capacity or utilization estimate.
type factoryLoad struct {
	FactoryId              int64
	PendingProductionCount int64
	ProducingCount         int64
	PendingShipmentCount   int64
}

// enrichFactoryLoads uses one grouped query for at most one hundred page IDs.
func enrichFactoryLoads(ctx context.Context, items []Factory) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	var rows []factoryLoad
	err := dao.Order.Ctx(ctx).Fields("factory_id", fmt.Sprintf("SUM(CASE WHEN status = '%s' THEN 1 ELSE 0 END) AS pending_production_count", domain.PendingProduction), fmt.Sprintf("SUM(CASE WHEN status = '%s' THEN 1 ELSE 0 END) AS producing_count", domain.Producing), fmt.Sprintf("SUM(CASE WHEN status = '%s' THEN 1 ELSE 0 END) AS pending_shipment_count", domain.PendingShipment)).WhereIn(dao.Order.Columns().FactoryId, ids).WhereIn(dao.Order.Columns().Status, []domain.Status{domain.PendingProduction, domain.Producing, domain.PendingShipment}).Group(dao.Order.Columns().FactoryId).Scan(&rows)
	if err != nil {
		return domain.Database(err)
	}
	byID := make(map[int64]factoryLoad, len(rows))
	for _, row := range rows {
		byID[row.FactoryId] = row
	}
	for i := range items {
		row := byID[items[i].ID]
		items[i].PendingProductionCount = row.PendingProductionCount
		items[i].ProducingCount = row.ProducingCount
		items[i].PendingShipmentCount = row.PendingShipmentCount
	}
	return nil
}

// customerTotals retains historical receipts separately from successful refund facts.
type customerTotals struct {
	CustomerId  int64
	OrdersCount int64
	PaidGoods   string
	LastOrderAt *time.Time
}

// enrichCustomers uses one SQL aggregate and one official visible-user batch for the current page.
func (s *serviceImpl) enrichCustomers(ctx context.Context, items []Customer) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	users := make([]usercap.UserID, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
		users = append(users, usercap.UserID(item.HostUserID))
	}
	var rows []customerTotals
	err := dao.Order.Ctx(ctx).Fields("customer_id", "COUNT(*) AS orders_count", "COALESCE(SUM(CASE WHEN paid_at IS NOT NULL THEN paid_goods_amount_fen ELSE 0 END),0) AS paid_goods", "MAX(created_at) AS last_order_at").WhereIn(dao.Order.Columns().CustomerId, ids).Group(dao.Order.Columns().CustomerId).Scan(&rows)
	if err != nil {
		return domain.Database(err)
	}
	byID := make(map[int64]customerTotals, len(rows))
	for _, row := range rows {
		byID[row.CustomerId] = row
	}
	profiles, err := s.users.BatchGet(ctx, users)
	if err != nil {
		return err
	}
	for i := range items {
		row, ok := byID[items[i].ID]
		if ok {
			amount, err := strconv.ParseInt(row.PaidGoods, 10, 64)
			if err != nil {
				return domain.Invalid()
			}
			items[i].OrdersCount = row.OrdersCount
			items[i].PaidGoodsAmountFen = amount
			items[i].LastOrderAt = domain.Milli(row.LastOrderAt)
		}
		if profiles != nil {
			if profile := profiles.Items[usercap.UserID(items[i].HostUserID)]; profile != nil {
				items[i].Nickname = profile.Nickname
			}
		}
	}
	return nil
}
