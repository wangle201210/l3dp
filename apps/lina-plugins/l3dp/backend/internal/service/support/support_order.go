// This file batches order numbers for already-authorized ticket and review pages without reading contacts or price snapshots.

package support

import (
	"context"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
)

// orderLink preserves the ownership pair from the scoped support record; IDs never come from a new public input.
type orderLink struct {
	orderID    int64
	customerID int64
}

// relatedOrderNumbers uses one primary-key batch and owner filter for at most one existing bounded page.
func relatedOrderNumbers(ctx context.Context, links []orderLink) (map[orderLink]string, error) {
	var (
		ids       = make([]int64, 0, len(links))
		customers = make([]int64, 0, len(links))
		out       = make(map[orderLink]string, len(links))
	)
	for _, link := range links {
		if link.orderID > 0 {
			ids = append(ids, link.orderID)
			customers = append(customers, link.customerID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID         int64
		CustomerID int64
		OrderNo    string
	}
	if err := dao.Order.Ctx(ctx).Fields("id,customer_id,order_no").WhereIn("id", ids).WhereIn("customer_id", customers).Scan(&rows); err != nil {
		return nil, domain.Database(err)
	}
	for _, row := range rows {
		out[orderLink{orderID: row.ID, customerID: row.CustomerID}] = row.OrderNo
	}
	return out, nil
}
