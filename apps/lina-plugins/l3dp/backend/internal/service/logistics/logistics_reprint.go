// Replacement parcels share the original order's commercial facts but have their own
// booking, route and signature. Only a ready reprint ticket can authorize dispatch.

package logistics

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// shipmentScope prevents the most recent reprint from replacing the original tracking record.
func shipmentScope(ctx context.Context, orderID, ticketID int64) *gdb.Model {
	m := dao.Shipment.Ctx(ctx).Where(do.Shipment{OrderId: orderID})
	if ticketID == 0 {
		return m.WhereNull(dao.Shipment.Columns().TicketId)
	}
	return m.Where(do.Shipment{TicketId: ticketID})
}

// authorizeTicket also applies to routes addressed by shipment ID alone.
func (s *serviceImpl) authorizeTicket(ctx context.Context, ticketID int64) error {
	if ticketID < 0 {
		return domain.Invalid()
	}
	if ticketID == 0 {
		return nil
	}
	_, err := s.access.Operator(ctx, "l3dp:support:read")
	return err
}

// readyReprint is scoped by the original order, customer and ticket, never by ticket ID alone.
func readyReprint(ctx context.Context, orderID, customerID, ticketID int64) *gdb.Model {
	return dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{
		Id: ticketID, OrderId: orderID, CustomerId: customerID,
		AfterSaleType: domain.AfterSaleReprint, AfterSaleState: domain.AfterSaleReady, Status: domain.Processing,
	})
}

// allowBooking is evaluated under the order lock both before booking and on a worker retry.
func allowBooking(ctx context.Context, order *entity.Order, ticketID int64) error {
	if order.FactoryId <= 0 {
		return domain.Conflict()
	}
	if ticketID == 0 {
		if order.Status != string(domain.PendingShipment) {
			return domain.Conflict()
		}
		return nil
	}
	if domain.AfterSaleDeadline(order.Status, order.DeliveredAt).IsZero() {
		return domain.Conflict()
	}
	value, err := readyReprint(ctx, order.Id, order.CustomerId, ticketID).Fields("id").LockUpdate().Value()
	if err != nil {
		return domain.Database(err)
	}
	if value.IsNil() {
		return domain.Conflict()
	}
	return nil
}

// finishReprint commits the first valid carrier signature and ticket closure in one transaction.
func finishReprint(ctx context.Context, order *entity.Order, row *entity.Shipment) error {
	now := time.Now().UTC()
	changed, err := readyReprint(ctx, order.Id, order.CustomerId, row.TicketId).Data(do.ServiceTicket{
		Status: domain.Closed, AfterSaleState: domain.AfterSaleDone, ClosedAt: &now,
	}).UpdateAndGetAffected()
	if err != nil {
		return domain.Database(err)
	}
	if changed != 1 {
		return domain.Conflict()
	}
	return nil
}
