// This file freezes recipient and factory facts before SF I/O and retains original request numbers during recovery.

package logistics

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// projection never returns private addresses or carrier authentication material.
func projection(r *entity.Shipment) Shipment {
	return Shipment{ID: r.Id, TicketID: r.TicketId, OrderID: r.OrderId, RequestNo: r.RequestNo, Product: r.CarrierProduct, TrackingNo: r.TrackingNo, Status: r.Status, LastError: r.LastError, PickedUpAt: domain.Milli(r.PickedUpAt), DeliveredAt: domain.Milli(r.DeliveredAt), HandedOverAt: domain.Milli(r.HandedOverAt), Version: r.Version}
}

// bookingProduct permits manual selection only when the order predates customer-selected shipping.
// An explicit invalid snapshot field must never silently re-enable manual selection.
func bookingProduct(snapshot, requested string) (string, error) {
	var terms *struct {
		Product json.RawMessage `json:"shippingProduct"`
	}
	if json.Unmarshal([]byte(snapshot), &terms) != nil || terms == nil {
		return "", domain.Invalid()
	}
	if terms.Product == nil {
		code, err := strconv.Atoi(requested)
		if err != nil || code < 1 || code > 99999 {
			return "", domain.Invalid()
		}
		return requested, nil
	}
	var product domain.ShippingProduct
	if json.Unmarshal(terms.Product, &product) != nil || (product != domain.SFStandard && product != domain.SFExpress) {
		return "", domain.Invalid()
	}
	if requested != "" && requested != string(product) {
		return "", domain.Conflict()
	}
	return string(product), nil
}

// Create claims a single active shipment; platform inputs cannot supply a factory, recipient or waybill number.
func (s *serviceImpl) Create(ctx context.Context, orderID int64, in Request) (Shipment, error) {
	if _, err := s.access.Operator(ctx, "l3dp:logistics:write"); err != nil {
		return Shipment{}, err
	}
	if err := s.authorizeTicket(ctx, in.TicketID); err != nil {
		return Shipment{}, err
	}
	if err := integration.ValidateSFParcel(in.Package); err != nil {
		return Shipment{}, err
	}
	if in.PickupStart <= 0 || in.PickupEnd < 0 || (in.PickupEnd > 0 && in.PickupEnd <= in.PickupStart) {
		return Shipment{}, domain.Invalid()
	}
	var row *entity.Shipment
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var o *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: orderID}).LockUpdate().Scan(&o); err != nil {
			return domain.Database(err)
		}
		if o == nil {
			return domain.NotFound()
		}
		if err := allowBooking(ctx, o, in.TicketID); err != nil {
			return err
		}
		if err := checkBookingRound(ctx, orderID, in); err != nil {
			return err
		}
		product, err := bookingProduct(o.PricingSnapshot, in.Product)
		if err != nil {
			return err
		}
		if err := shipmentScope(ctx, orderID, in.TicketID).WhereNotIn("status", []domain.Status{domain.Cancelled, domain.ReprintException}).Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row != nil {
			// A timeout may leave the original booking live. Never submit its frozen details
			// on behalf of an edited request, even if SF has yet to accept the original.
			if row.CarrierProduct != product || domain.Milli(row.PickupStartAt) != in.PickupStart ||
				domain.Milli(row.PickupEndAt) != in.PickupEnd || !integration.SameSFParcel([]byte(row.PackageSnapshot), in.Package) {
				return domain.Conflict()
			}
			return nil
		}
		var f *entity.Factory
		if err := dao.Factory.Ctx(ctx).Unscoped().Where(do.Factory{Id: o.FactoryId}).Scan(&f); err != nil {
			return domain.Database(err)
		}
		if f == nil {
			return domain.NotFound()
		}
		var receiver shipmentContact
		if json.Unmarshal([]byte(o.ReceiverSnapshot), &receiver) != nil ||
			!domain.ValidSFAddress(receiver.Name, receiver.Phone, receiver.Province, receiver.City, receiver.District, receiver.Address) ||
			!domain.ValidSFAddress(f.ContactName, f.ContactPhone, f.Province, f.City, f.District, f.Address) {
			return domain.Invalid()
		}
		sender, err := json.Marshal(shipmentContact{f.ContactName, f.ContactPhone, f.Province, f.City, f.District, f.Address})
		if err != nil {
			return domain.Invalid()
		}
		// Attempt numbers stay unique across the commercial order and all of its reprints.
		var prior *entity.Shipment
		if err = dao.Shipment.Ctx(ctx).Fields("attempt_no").Where(do.Shipment{OrderId: orderID}).OrderDesc("attempt_no").Scan(&prior); err != nil {
			return domain.Database(err)
		}
		attempt := 1
		if prior != nil {
			attempt = prior.AttemptNo + 1
		}
		no, err := domain.Number("F")
		if err != nil {
			return err
		}
		data := do.Shipment{OrderId: orderID, FactoryId: f.Id, RequestNo: no, AttemptNo: attempt, CarrierProduct: product, SenderSnapshot: string(sender), ReceiverSnapshot: o.ReceiverSnapshot, PackageSnapshot: string(in.Package), PickupStartAt: ptrTime(in.PickupStart), PickupEndAt: ptrTime(in.PickupEnd), Status: domain.Created}
		if in.TicketID > 0 {
			data.TicketId = in.TicketID
		}
		id, err := dao.Shipment.Ctx(ctx).Data(data).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		row = &entity.Shipment{Id: id, TicketId: in.TicketID, OrderId: orderID, FactoryId: f.Id, RequestNo: no, AttemptNo: attempt, CarrierProduct: product, SenderSnapshot: string(sender), ReceiverSnapshot: o.ReceiverSnapshot, PackageSnapshot: string(in.Package), PickupStartAt: ptrTime(in.PickupStart), PickupEndAt: ptrTime(in.PickupEnd), Status: string(domain.Created)}
		return nil
	})
	if err != nil {
		return Shipment{}, err
	}
	return s.dispatch(ctx, row)
}

// shipmentContact mirrors the immutable commercial address used by the SF client.
type shipmentContact struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Province string `json:"province"`
	City     string `json:"city"`
	District string `json:"district"`
	Address  string `json:"address"`
}

// reserveAttempt protects a create or cancel while the carrier request is in flight.
func reserveAttempt(data *do.Shipment) {
	now := time.Now().UTC()
	next := now.Add(time.Minute)
	data.LastAttemptAt = &now
	data.NextActionAt = &next
	data.AttemptCount = gdb.Raw("attempt_count + 1")
}

// dispatchPending caps a reservation at one minute even when the next automatic query is deferred longer.
func dispatchPending(row *entity.Shipment) bool {
	if row.LastAttemptAt == nil || row.NextActionAt == nil || !row.NextActionAt.After(time.Now()) || time.Since(*row.LastAttemptAt) >= time.Minute {
		return false
	}
	// An accepted waybill normally waits five minutes for polling. Only cancellation claims a minute.
	return row.Status == string(domain.Unknown) ||
		(row.Status == string(domain.Ordered) && row.NextActionAt.Sub(*row.LastAttemptAt) == time.Minute)
}

// dispatch claims the persisted original request before external creation and loads its result without a user-scoped detail call.
func (s *serviceImpl) dispatch(ctx context.Context, row *entity.Shipment) (Shipment, error) {
	if row.Status != string(domain.Created) && row.Status != string(domain.Failed) {
		return s.recoverShipment(ctx, row)
	}
	// Bound the entire operation, including time waiting for the claim, below its one-minute lease.
	dispatchCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	claimed, err := claimDispatch(dispatchCtx, row)
	if err != nil {
		return Shipment{}, err
	}
	if !claimed {
		current, err := loadShipment(ctx, row.Id)
		if err != nil {
			return Shipment{}, err
		}
		return projection(current), nil
	}
	row.Version++ // Keep the claim version for failure diagnostics even if SF times out.
	req := integration.ShipmentRequest{Number: row.RequestNo, Product: row.CarrierProduct, Sender: json.RawMessage(row.SenderSnapshot), Receiver: json.RawMessage(row.ReceiverSnapshot), Package: json.RawMessage(row.PackageSnapshot)}
	if row.PickupStartAt != nil {
		req.PickupStart = *row.PickupStartAt
	}
	if row.PickupEndAt != nil {
		req.PickupEnd = *row.PickupEndAt
	}
	result, err := s.remote.CreateShipment(dispatchCtx, req)
	if err != nil {
		return Shipment{}, err
	}
	if result.Number != row.RequestNo {
		return Shipment{}, domain.Conflict()
	}
	if err = applyObserved(ctx, row, result, false); err != nil {
		return Shipment{}, err
	}
	current, err := loadShipment(ctx, row.Id)
	if err != nil {
		return Shipment{}, err
	}
	return projection(current), nil
}

// claimDispatch follows the order-then-shipment lock order and prevents stale workers from dispatching a terminal or already-claimed row.
func claimDispatch(ctx context.Context, expected *entity.Shipment) (bool, error) {
	claimed := false
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: expected.OrderId}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		var row *entity.Shipment
		if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: expected.Id}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if order == nil || row == nil {
			return domain.NotFound()
		}
		if row.Version != expected.Version || row.OrderId != order.Id || row.TicketId != expected.TicketId || row.PickedUpAt != nil || row.TrackingNo != "" || (row.Status != string(domain.Created) && row.Status != string(domain.Failed)) {
			return nil
		}
		if err := allowBooking(ctx, order, row.TicketId); err != nil {
			return err
		}
		// Automatic recovery and explicit retries both dispatch the original booking.
		product, err := bookingProduct(order.PricingSnapshot, row.CarrierProduct)
		if err != nil {
			return err
		}
		if product != expected.CarrierProduct || product != row.CarrierProduct {
			return domain.Conflict()
		}
		data := do.Shipment{Status: domain.Unknown, Version: gdb.Raw("version + 1")}
		reserveAttempt(&data)
		if _, err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: row.Id, Version: row.Version}).Data(data).Update(); err != nil {
			return domain.Database(err)
		}
		claimed = true
		return nil
	})
	return claimed, err
}

// loadShipment is an internal original-row projection for callers already authorized by a route or selected by the scheduler.
func loadShipment(ctx context.Context, id int64) (*entity.Shipment, error) {
	var row *entity.Shipment
	if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id}).Scan(&row); err != nil {
		return nil, domain.Database(err)
	}
	if row == nil {
		return nil, domain.NotFound()
	}
	return row, nil
}

// queryShipment keeps independent acceptance evidence even if the subsequent route query times out.
// A query-specific cancellation hint carries no route or acceptance facts.
func (s *serviceImpl) queryShipment(ctx context.Context, row *entity.Shipment) (integration.ShipmentResult, error) {
	result, err := s.remote.QueryShipment(ctx, row.RequestNo)
	if err != nil {
		// Factory handover records a local observation. Only verified carrier
		// pickup or delivery prevents rechecking the original cancellation.
		if result.CancellationCheck && result.Number == row.RequestNo && row.TrackingNo != "" &&
			row.Status == string(domain.Ordered) && row.PickedUpAt == nil && row.DeliveredAt == nil {
			return integration.ShipmentResult{Number: row.RequestNo, CancellationCheck: true}, err
		}
		if row.TrackingNo == "" && result.Number == row.RequestNo && result.State == string(domain.Ordered) && result.TrackingNo != "" {
			// Use a short write budget even when the route request consumed its deadline.
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer cancel()
			accepted := integration.ShipmentResult{Number: row.RequestNo, CarrierOrderNo: row.RequestNo, State: string(domain.Ordered), TrackingNo: result.TrackingNo}
			if saveErr := applyObserved(saveCtx, row, accepted, false); saveErr != nil {
				return integration.ShipmentResult{}, saveErr
			}
		}
		return integration.ShipmentResult{}, err
	}
	if result.Number != row.RequestNo {
		return integration.ShipmentResult{}, domain.Conflict()
	}
	return result, nil
}

// recoverShipment retries creation only after an authenticated query explicitly confirms the original request was not accepted.
func (s *serviceImpl) recoverShipment(ctx context.Context, row *entity.Shipment) (Shipment, error) {
	if dispatchPending(row) || row.Status == string(domain.Cancelled) || row.Status == string(domain.ReprintException) {
		return Shipment{}, domain.Conflict()
	}
	result, err := s.queryShipment(ctx, row)
	if result.CancellationCheck {
		// Recovery must never initiate a cancellation the platform did not request.
		requested, lookupErr := dao.ShipmentEvent.Ctx(ctx).Where(cancellationIntent(row.Id)).Exist()
		if lookupErr != nil {
			return Shipment{}, domain.Database(lookupErr)
		}
		if !requested {
			return Shipment{}, err
		}
		err = s.verifyCancellation(ctx, row)
	} else if err == nil {
		err = applyObserved(ctx, row, result, false)
	}
	if err != nil {
		return Shipment{}, err
	}
	// A confirmed absence can also finalize a cancellation. Retry only a committed failure.
	if row.Status == string(domain.Failed) && row.PickedUpAt == nil {
		return s.dispatch(ctx, row)
	}
	current, err := loadShipment(ctx, row.Id)
	if err != nil {
		return Shipment{}, err
	}
	return projection(current), nil
}

// Retry always queries the existing request before deciding whether original-key creation is still needed.
func (s *serviceImpl) Retry(ctx context.Context, id int64) (Shipment, error) {
	if _, err := s.access.Operator(ctx, "l3dp:logistics:write"); err != nil {
		return Shipment{}, err
	}
	var row *entity.Shipment
	if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id}).Scan(&row); err != nil {
		return Shipment{}, domain.Database(err)
	}
	if row == nil {
		return Shipment{}, domain.NotFound()
	}
	if err := s.authorizeTicket(ctx, row.TicketId); err != nil {
		return Shipment{}, err
	}
	if row.TicketId > 0 && row.DeliveredAt != nil {
		return projection(row), nil
	}
	return s.recoverShipment(ctx, row)
}

// Cancel releases the per-order active constraint only after an authenticated SF result confirms cancellation/nonacceptance.
func (s *serviceImpl) Cancel(ctx context.Context, id int64) error {
	if _, err := s.access.Operator(ctx, "l3dp:logistics:write"); err != nil {
		return err
	}
	var row *entity.Shipment
	if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id}).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil {
		return domain.NotFound()
	}
	if err := s.authorizeTicket(ctx, row.TicketId); err != nil {
		return err
	}
	if row.Status == string(domain.Cancelled) {
		return nil
	}
	if row.PickedUpAt != nil || dispatchPending(row) {
		return domain.Conflict()
	}
	result, err := s.queryShipment(ctx, row)
	if result.CancellationCheck {
		// Explicit platform cancellation also covers bookings made before intent recording.
		return s.verifyCancellation(ctx, row)
	}
	if err != nil {
		return err
	}
	if result.Unserviceable {
		if err = applyObserved(ctx, row, result, false); err != nil {
			return err
		}
		if row.Status != string(domain.Cancelled) {
			return domain.Conflict()
		}
		return nil
	}
	if result.State == string(domain.Failed) {
		assigned, err := hasWaybillEvidence(ctx, row)
		if err != nil {
			return err
		}
		if assigned {
			return domain.Conflict()
		}
		result.State = string(domain.Cancelled)
		return applyObserved(ctx, row, result, false)
	}
	// Reserve even an order still in manual screening. Limit the remote call to less than its lease.
	cancelCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	pickedUp := result.State == string(domain.PickedUp) || result.State == string(domain.Delivered)
	if err = applyObserved(cancelCtx, row, result, !pickedUp); err != nil {
		return err
	}
	if pickedUp {
		return domain.Conflict()
	}
	return s.cancelReserved(cancelCtx, row)
}

// verifyCancellation claims the unchanged local waybill, preserving its status until SF confirms cancellation.
func (s *serviceImpl) verifyCancellation(ctx context.Context, row *entity.Shipment) error {
	cancelCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	current := integration.ShipmentResult{Number: row.RequestNo, State: row.Status, TrackingNo: row.TrackingNo}
	if err := applyObserved(cancelCtx, row, current, true); err != nil {
		return err
	}
	return s.cancelReserved(cancelCtx, row)
}

// cancelReserved accepts only a verified receipt under the original number and the reserved version.
func (s *serviceImpl) cancelReserved(ctx context.Context, row *entity.Shipment) error {
	result, err := s.remote.CancelShipment(ctx, row.RequestNo)
	if err != nil {
		return err
	}
	if result.Number != row.RequestNo || result.State != string(domain.Cancelled) {
		return domain.Conflict()
	}
	return applyObserved(ctx, row, result, false)
}

// Get validates commercial visibility before returning shipment history; no recipient details are exposed to merchants.
func (s *serviceImpl) Get(ctx context.Context, id int64, view ordering.View) (Detail, error) {
	return s.GetForTicket(ctx, id, 0, view)
}

// GetForTicket checks order ownership and the requested support scope before selecting a waybill.
func (s *serviceImpl) GetForTicket(ctx context.Context, id, ticketID int64, view ordering.View) (Detail, error) {
	if ticketID < 0 {
		return Detail{}, domain.Invalid()
	}
	if ticketID > 0 && view != ordering.Customer && view != ordering.Platform {
		return Detail{}, domain.Denied()
	}
	if view == ordering.Platform {
		if err := s.authorizeTicket(ctx, ticketID); err != nil {
			return Detail{}, err
		}
	}
	order, err := s.orders.Get(ctx, id, view)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Events: []Event{}}
	if ticketID > 0 {
		found, err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{
			Id: ticketID, OrderId: id, CustomerId: order.Order.CustomerID, AfterSaleType: domain.AfterSaleReprint,
		}).WhereIn("after_sale_state", []domain.AfterSaleState{domain.AfterSaleReady, domain.AfterSaleDone}).Exist()
		if err != nil {
			return Detail{}, domain.Database(err)
		}
		if !found {
			return Detail{}, domain.NotFound()
		}
		var terms struct {
			Product domain.ShippingProduct `json:"shippingProduct"`
		}
		if err := json.Unmarshal(order.Order.FeesSnapshot, &terms); err != nil {
			return Detail{}, domain.Invalid()
		}
		detail.ShippingProduct = string(terms.Product)
	}
	var row *entity.Shipment
	if err := shipmentScope(ctx, id, ticketID).OrderDesc("id").Scan(&row); err != nil {
		return Detail{}, domain.Database(err)
	}
	if row == nil {
		return detail, nil
	}
	var rows []*entity.ShipmentEvent
	if err := dao.ShipmentEvent.Ctx(ctx).Where(do.ShipmentEvent{ShipmentId: row.Id, Source: domain.CarrierSF}).OrderDesc("event_at").OrderDesc("id").Limit(100).Scan(&rows); err != nil {
		return Detail{}, domain.Database(err)
	}
	events := make([]Event, 0, len(rows))
	for _, e := range rows {
		events = append(events, Event{Type: e.EventType, At: domain.Milli(e.EventAt), Description: e.Description})
	}
	shipment := projection(row)
	if view != ordering.Platform {
		shipment.LastError = ""
	}
	detail.Shipment, detail.Events = shipment, events
	return detail, nil
}

// Handover records factory confirmation while commercial shipping still waits for actual SF pickup.
func (s *serviceImpl) Handover(ctx context.Context, id int64) error {
	if _, err := s.access.Operator(ctx, "l3dp:logistics:write"); err != nil {
		return err
	}
	return dao.Shipment.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Shipment
		if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil {
			return domain.NotFound()
		}
		if err := s.authorizeTicket(ctx, row.TicketId); err != nil {
			return err
		}
		if row.HandedOverAt != nil {
			return nil
		}
		if row.TicketId > 0 && row.DeliveredAt != nil {
			return domain.Conflict()
		}
		// A handover would advance the version reserved for an in-flight SF cancellation.
		if dispatchPending(row) {
			return domain.Conflict()
		}
		if row.Status != string(domain.Ordered) && row.Status != string(domain.PickedUp) && row.Status != string(domain.Delivered) {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		if _, err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: id, Version: row.Version}).Data(do.Shipment{HandedOverAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
