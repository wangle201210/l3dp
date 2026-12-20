// Replacement parcels share the original order's commercial facts but have their own
// booking, route and signature. Only a ready reprint ticket can authorize dispatch.

package logistics

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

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

// checkBookingRound runs under the order lock. Only the most recently retired parcel
// can authorize a new booking. Never dispatch an old form against a newer round.
func checkBookingRound(ctx context.Context, orderID int64, in Request) error {
	if in.PreviousShipmentID < 0 || (in.TicketID == 0 && in.PreviousShipmentID != 0) {
		return domain.Invalid()
	}
	if in.TicketID == 0 {
		return nil
	}
	previous, err := shipmentScope(ctx, orderID, in.TicketID).Fields("id").
		WhereIn("status", []domain.Status{domain.Cancelled, domain.ReprintException}).
		OrderDesc("id").Limit(1).Value()
	if err != nil {
		return domain.Database(err)
	}
	if previous.Int64() != in.PreviousShipmentID {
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

// ReprintException serializes the operator decision with booking, carrier callbacks and weekly settlement.
// A retry against the same shipment fails the version check, even if another parcel is now in transit.
func (s *serviceImpl) ReprintException(ctx context.Context, id int64, in ExceptionInput) error {
	in.Reason = strings.TrimSpace(in.Reason)
	if id <= 0 || in.TicketID <= 0 || in.Version == nil || *in.Version < 0 ||
		(in.Action != Rebook && in.Action != CloseClaim) || in.Reason == "" ||
		utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) {
		return domain.Invalid()
	}
	actor, err := s.access.Operator(ctx, "l3dp:logistics:write")
	if err != nil {
		return err
	}
	if err = s.authorizeTicket(ctx, in.TicketID); err != nil {
		return err
	}
	if _, err = s.access.Operator(ctx, "l3dp:support:write"); err != nil {
		return err
	}
	key := do.Shipment{Id: id, TicketId: in.TicketID}
	orderID, err := dao.Shipment.Ctx(ctx).Where(key).Fields("order_id").Value()
	if err != nil {
		return domain.Database(err)
	}
	if orderID.IsNil() {
		return domain.NotFound()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: orderID.Int64()}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil || order.SettlementId != 0 || domain.AfterSaleDeadline(order.Status, order.DeliveredAt).IsZero() {
			return domain.Conflict()
		}
		var row *entity.Shipment
		// A second decision is safe only before any subsequent booking. Check
		// this under the same order lock as Create, including for stale browsers.
		if err := shipmentScope(ctx, order.Id, in.TicketID).OrderDesc("id").Limit(1).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil || row.Id != id || row.Version != *in.Version || row.PickedUpAt == nil || row.DeliveredAt != nil {
			return domain.Conflict()
		}
		closingRebook := row.Status == string(domain.ReprintException) && in.Action == CloseClaim
		if row.Status != string(domain.PickedUp) && !closingRebook {
			return domain.Conflict()
		}
		ticket, err := readyReprint(ctx, order.Id, order.CustomerId, in.TicketID).Fields("id").LockUpdate().Value()
		if err != nil {
			return domain.Database(err)
		}
		if ticket.IsNil() {
			return domain.Conflict()
		}
		if in.Action == CloseClaim {
			// Preserve the approval note. Only manual closure sets resolved_at in addition to closed_at.
			now := time.Now().UTC()
			n, err := readyReprint(ctx, order.Id, order.CustomerId, in.TicketID).Data(do.ServiceTicket{
				Status: domain.Closed, AfterSaleState: domain.AfterSaleDone, ResolvedAt: &now, ClosedAt: &now,
			}).UpdateAndGetAffected()
			if err != nil {
				return domain.Database(err)
			}
			if n != 1 {
				return domain.Conflict()
			}
		}
		return retireReprint(ctx, row, actor, in)
	})
}

// retireReprint keeps the private reason and operator in a platform event, outside the SF timeline.
func retireReprint(ctx context.Context, row *entity.Shipment, actor string, in ExceptionInput) error {
	payload, err := json.Marshal(struct {
		Actor  string          `json:"operatorId"`
		Action ExceptionAction `json:"action"`
	}{actor, in.Action})
	if err != nil {
		return domain.Invalid()
	}
	// A follow-up closure must preserve the initial decision, operator and private note.
	eventKey := "reprint_exception"
	if row.Status == string(domain.ReprintException) {
		eventKey = "reprint_exception_closed"
	}
	now := time.Now().UTC()
	_, err = dao.ShipmentEvent.Ctx(ctx).Data(do.ShipmentEvent{
		ShipmentId: row.Id, Source: platformSource, SourceEventKey: eventKey, EventType: waybillException,
		EventAt: &now, Description: in.Reason, Payload: string(payload),
	}).Insert()
	if err != nil {
		return domain.Database(err)
	}
	n, err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: row.Id, Version: row.Version}).Data(do.Shipment{
		Status: domain.ReprintException, LastError: in.Reason, Version: gdb.Raw("version + 1"),
	}).UpdateAndGetAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		return domain.Conflict()
	}
	return nil
}
