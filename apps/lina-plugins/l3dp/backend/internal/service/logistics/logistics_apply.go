// This file records authenticated carrier facts in order-first transactions and never auto-completes signed orders.

package logistics

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// Platform observations are durable across workers and never represent SF routes.
type shipmentEventSource string
type shipmentEventType string

const (
	platformSource   shipmentEventSource = "platform"
	cancelRequested  shipmentEventType   = "cancel_requested"
	waybillException shipmentEventType   = "exception"
)

// cancellationIntent is unique per shipment attempt, including repeated operator requests.
func cancellationIntent(id int64) do.ShipmentEvent {
	return do.ShipmentEvent{ShipmentId: id, Source: platformSource, SourceEventKey: cancelRequested, EventType: cancelRequested}
}

// waybillConflict marks a refusal with no usable mother number. Keep child numbers out of tracking and PDF lookup.
func waybillConflict(id int64) do.ShipmentEvent {
	return do.ShipmentEvent{ShipmentId: id, Source: platformSource, SourceEventKey: "refusal_with_waybill", EventType: waybillException}
}

// hasWaybillEvidence also protects a conflicting refusal across restarts and later contradictory SF replies.
func hasWaybillEvidence(ctx context.Context, row *entity.Shipment) (bool, error) {
	if row.TrackingNo != "" || row.Status == string(domain.Ordered) {
		return true, nil
	}
	found, err := dao.ShipmentEvent.Ctx(ctx).Where(waybillConflict(row.Id)).Exist()
	if err != nil {
		return false, domain.Database(err)
	}
	return found, nil
}

// Apply accepts only protocol-authenticated carrier facts and locks the commercial order first.
func (s *serviceImpl) Apply(ctx context.Context, result integration.ShipmentResult) error {
	var found *entity.Shipment
	if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{RequestNo: result.Number}).Scan(&found); err != nil {
		return domain.Database(err)
	}
	if found == nil {
		return domain.NotFound()
	}
	return applyObserved(ctx, found, result, false)
}

// applyObserved returns the committed status and version to the worker. A cancellation
// reserves the request in the same transaction as its preflight query, even without a waybill.
func applyObserved(ctx context.Context, found *entity.Shipment, result integration.ShipmentResult, claimCancel bool) error {
	if result.State == string(domain.Waiting) {
		result.State = string(domain.Unknown)
	}
	version, status := found.Version, found.Status
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		var row *entity.Shipment
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: found.OrderId}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: found.Id}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if order == nil || row == nil {
			return domain.NotFound()
		}
		if row.Version != found.Version || row.RequestNo != result.Number || row.OrderId != order.Id || row.TicketId != found.TicketId {
			return domain.Conflict()
		}
		if err := applyLocked(ctx, order, row, result, claimCancel); err != nil {
			return err
		}
		version, status = row.Version, row.Status
		return nil
	})
	if err == nil {
		found.Version, found.Status = version, status
	}
	return err
}

// applyLocked preserves monotonic logistics facts before persisting the current projection.
func applyLocked(ctx context.Context, order *entity.Order, row *entity.Shipment, result integration.ShipmentResult, claimCancel bool) error {
	// Shipment routes and private PDFs must stay tied to the original mother waybill.
	if row.TrackingNo != "" && result.TrackingNo != "" && row.TrackingNo != result.TrackingNo {
		return domain.Conflict()
	}
	if row.Status == string(domain.ReprintException) {
		// Late tracking belongs to the retired parcel. It must never close a replacement booking.
		return persistRoutes(ctx, row.Id, result.Events)
	}
	if row.Status == string(domain.Cancelled) && result.State != string(domain.Cancelled) {
		return domain.Conflict()
	}
	if row.DeliveredAt != nil && (row.TicketId > 0 || result.State != string(domain.Delivered)) {
		// Partial SF responses may include new route nodes without repeating the signature.
		return persistRoutes(ctx, row.Id, result.Events)
	}
	if result.Unserviceable {
		return applyRefusal(ctx, row, result)
	}
	if row.PickedUpAt != nil && (result.State == string(domain.Ordered) || result.State == string(domain.Failed) || result.State == string(domain.Unknown)) {
		return persistRoutes(ctx, row.Id, result.Events)
	}
	if result.State == string(domain.Failed) || result.State == string(domain.Unknown) {
		assigned, err := hasWaybillEvidence(ctx, row)
		if err != nil {
			return err
		}
		if assigned {
			return domain.Conflict()
		}
	}
	// Only verified nonacceptance can resolve a screening cancellation after a lost reply.
	// Check under the same lock that guards cancellation and dispatch claims.
	if result.State == string(domain.Failed) {
		requested, err := dao.ShipmentEvent.Ctx(ctx).Where(cancellationIntent(row.Id)).Exist()
		if err != nil {
			return domain.Database(err)
		}
		if requested {
			result.State = string(domain.Cancelled)
		}
	}
	// The commercial order records the first verified signature. Later route batches
	// still add history but must not give the shipment a different delivery time.
	if row.TicketId == 0 && result.State == string(domain.Delivered) && order.DeliveredAt != nil {
		result.DeliveredAt = *order.DeliveredAt
	}
	data, err := carrierData(row, result)
	if err != nil {
		return err
	}
	if err = orderCarrierFacts(ctx, order, row, result); err != nil {
		return err
	}
	if claimCancel {
		reserveAttempt(&data)
		intent := cancellationIntent(row.Id)
		intent.EventAt = data.LastAttemptAt
		if _, err := dao.ShipmentEvent.Ctx(ctx).Data(intent).InsertIgnore(); err != nil {
			return domain.Database(err)
		}
	}
	if _, err = dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: row.Id, Version: row.Version}).Data(data).Update(); err != nil {
		return domain.Database(err)
	}
	row.Version++
	row.Status = result.State
	return persistRoutes(ctx, row.Id, result.Events)
}

// applyRefusal releases only a matched request without an assigned waybill. Conflicting evidence
// keeps the booking active for reconciliation, without erasing a previously verified tracking number.
func applyRefusal(ctx context.Context, row *entity.Shipment, result integration.ShipmentResult) error {
	if row.PickedUpAt != nil {
		return nil
	}
	status := domain.Cancelled
	next := time.Now().UTC().Add(5 * time.Minute)
	data := do.Shipment{NextActionAt: &next, Version: gdb.Raw("version + 1"), LastError: "顺丰确认不可收派，本次预约已结束。请核对收寄地址和顺丰产品后重新预约。"}
	assigned := result.TrackingNo != "" || result.UnverifiedWaybill
	if result.UnverifiedWaybill && row.TrackingNo == "" {
		event := waybillConflict(row.Id)
		now := time.Now().UTC()
		event.EventAt = &now
		if _, err := dao.ShipmentEvent.Ctx(ctx).Data(event).InsertIgnore(); err != nil {
			return domain.Database(err)
		}
	}
	if !assigned {
		var err error
		assigned, err = hasWaybillEvidence(ctx, row)
		if err != nil {
			return err
		}
	}
	if assigned {
		status = domain.Unknown
		if row.Status == string(domain.Ordered) {
			status = domain.Ordered
		}
		if row.TrackingNo == "" && result.TrackingNo != "" {
			data.TrackingNo = result.TrackingNo
		}
		data.LastError = "顺丰返回不可收派，但已有运单记录。请联系顺丰核对原单，暂勿重新预约。"
	}
	data.Status = status
	if _, err := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: row.Id, Version: row.Version}).Data(data).Update(); err != nil {
		return domain.Database(err)
	}
	row.Status = string(status)
	row.Version++
	return nil
}

// carrierData validates the immutable pickup/delivery prerequisites without touching commercial state.
func carrierData(row *entity.Shipment, result integration.ShipmentResult) (do.Shipment, error) {
	next := time.Now().UTC().Add(5 * time.Minute)
	data := do.Shipment{Status: result.State, NextActionAt: &next, LastError: "", Version: gdb.Raw("version + 1")}
	if result.CarrierOrderNo != "" {
		data.CarrierOrderNo = result.CarrierOrderNo
	}
	if result.TrackingNo != "" {
		data.TrackingNo = result.TrackingNo
	}
	switch domain.Status(result.State) {
	case domain.PickedUp, domain.Delivered:
		if result.TrackingNo == "" && row.TrackingNo == "" {
			return data, domain.Conflict()
		}
		pickup := result.PickedUpAt
		if row.PickedUpAt != nil {
			pickup = *row.PickedUpAt
		}
		if pickup.IsZero() {
			pickup = result.DeliveredAt
		}
		if pickup.IsZero() {
			return data, domain.Invalid()
		}
		pickup = pickup.UTC()
		data.PickedUpAt = &pickup
		if result.State == string(domain.Delivered) {
			if result.DeliveredAt.IsZero() {
				return data, domain.Invalid()
			}
			delivery := result.DeliveredAt.UTC()
			data.DeliveredAt = &delivery
		}
	case domain.Cancelled:
		if row.PickedUpAt != nil {
			return data, domain.Conflict()
		}
	case domain.Ordered, domain.Unknown, domain.Failed:
	default:
		return data, domain.Invalid()
	}
	return data, nil
}

// orderCarrierFacts advances actual shipping and signature facts, never order completion.
func orderCarrierFacts(ctx context.Context, order *entity.Order, row *entity.Shipment, result integration.ShipmentResult) error {
	if result.State != string(domain.PickedUp) && result.State != string(domain.Delivered) {
		return nil
	}
	if row.TicketId > 0 {
		if result.State == string(domain.Delivered) {
			return finishReprint(ctx, order, row)
		}
		return nil
	}
	if order.Status != string(domain.PendingShipment) && order.Status != string(domain.Shipped) && order.Status != string(domain.Completed) {
		return domain.Conflict()
	}
	if order.Status == string(domain.PendingShipment) {
		if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: order.Id, Version: order.Version}).Data(do.Order{Status: domain.Shipped, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		if err := carrierEvent(ctx, order.Id, "shipped:"+row.RequestNo, domain.EventShipped, order.Status); err != nil {
			return err
		}
	}
	if result.State == string(domain.Delivered) && order.DeliveredAt == nil {
		delivery := result.DeliveredAt.UTC()
		if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: order.Id}).Data(do.Order{DeliveredAt: &delivery, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		if err := carrierEvent(ctx, order.Id, "delivered:"+row.RequestNo, domain.EventDelivered, string(domain.Shipped)); err != nil {
			return err
		}
	}
	return nil
}

// carrierEvent writes one stable external-number event inside its caller's transaction.
func carrierEvent(ctx context.Context, id int64, key string, kind domain.EventType, from string) error {
	_, err := dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: id, EventKey: key, EventType: kind, FromStatus: from, ToStatus: domain.Shipped, ActorType: domain.ActorSystem}).Insert()
	if err != nil {
		return domain.Database(err)
	}
	return nil
}

// persistRoutes uses the provider event key to absorb repeated query or callback route nodes.
func persistRoutes(ctx context.Context, id int64, events []integration.ShipmentEvent) error {
	batch := make([]do.ShipmentEvent, 0, len(events))
	for _, e := range events {
		if e.Key == "" || e.At.IsZero() {
			return domain.Invalid()
		}
		typeValue := domain.Status(e.Type)
		if typeValue == "" {
			typeValue = domain.Unknown
		}
		if typeValue != domain.PickedUp && typeValue != domain.Delivered && typeValue != domain.Unknown {
			return domain.Invalid()
		}
		payload, err := json.Marshal(struct {
			CarrierCode string `json:"carrierCode"`
			Address     string `json:"address,omitempty"`
		}{e.Code, e.Address})
		if err != nil {
			return domain.Invalid()
		}
		batch = append(batch, do.ShipmentEvent{ShipmentId: id, Source: domain.CarrierSF, SourceEventKey: e.Key, EventType: typeValue, EventAt: &e.At, Description: e.Description, Payload: string(payload)})
	}
	if len(batch) == 0 {
		return nil
	}
	if _, err := dao.ShipmentEvent.Ctx(ctx).Data(batch).InsertIgnore(); err != nil {
		return domain.Database(err)
	}
	return nil
}

// ProcessPending queries only fixed-size eligible records; remote failure retains recovery state instead of fabricating progress.
func (s *serviceImpl) ProcessPending(ctx context.Context, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	// Leave time within the batch deadline to persist diagnostics after a carrier timeout.
	deadline, _ := ctx.Deadline()
	recoveryCtx, cancelRecovery := context.WithDeadline(ctx, deadline.Add(-time.Second))
	defer cancelRecovery()
	var rows []*entity.Shipment
	if err := dao.Shipment.Ctx(ctx).WhereIn("status", []domain.Status{domain.Created, domain.Unknown, domain.Ordered, domain.PickedUp, domain.Failed}).WhereLTE("next_action_at", time.Now().UTC()).OrderAsc("next_action_at").OrderAsc("id").Limit(min(max(limit, 1), 100)).Scan(&rows); err != nil {
		return domain.Database(err)
	}
	var failures []error
	for _, r := range rows {
		if recoveryCtx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(recoveryCtx.Err()))...)
		}
		observed := r.Version
		_, err := s.recoverShipment(recoveryCtx, r)
		now := time.Now().UTC()
		next := now.Add(5 * time.Minute)
		// Successful observations already updated the diagnostic under lock, including explicit refusals.
		data := do.Shipment{AttemptCount: gdb.Raw("attempt_count + 1"), LastAttemptAt: &now, NextActionAt: &next}
		if err != nil {
			data.LastError = "顺丰请求待查询，请检查集成配置及原单结果"
			if r.Version != observed {
				// A resend already recorded its start time. Backoff must not restart the one-minute lease.
				data.LastAttemptAt = nil
			}
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp shipment recovery failed request=%s", r.RequestNo)
		}
		// Only the worker's own version may receive its timer. A newer claim must remain untouched.
		if _, dbErr := dao.Shipment.Ctx(ctx).Where(do.Shipment{Id: r.Id, Version: r.Version}).Data(data).Update(); dbErr != nil {
			return domain.Database(dbErr)
		}
	}
	return errors.Join(failures...)
}
