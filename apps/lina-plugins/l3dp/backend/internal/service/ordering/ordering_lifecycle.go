// This file serializes review/refund qualification and authorized production/completion transitions.

package ordering

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/pricing"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// assignmentDetail is kept in private order history. Zero means this order had no earlier assignment.
type assignmentDetail struct {
	FromFactoryID int64 `json:"fromFactoryId"`
	ToFactoryID   int64 `json:"toFactoryId"`
}

// locked returns a row protected for the entire owner's transaction.
func locked(ctx context.Context, id int64) (*entity.Order, error) {
	var r *entity.Order
	if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).LockUpdate().Scan(&r); err != nil {
		return nil, domain.Database(err)
	}
	if r == nil {
		return nil, domain.NotFound()
	}
	return r, nil
}

// update applies one versioned transition and its event together, with no external requests in the transaction.
func update(ctx context.Context, r *entity.Order, data do.Order, kind domain.EventType, note string, customerID int64, operator string) error {
	data.Version = gdb.Raw("version + 1")
	result, err := dao.Order.Ctx(ctx).Where(do.Order{Id: r.Id, Version: r.Version}).Data(data).Update()
	if err != nil {
		return domain.Database(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		return domain.Conflict()
	}
	return recordUpdate(ctx, r, data, kind, note, customerID, operator)
}

// recordUpdate shares the versioned event key between commercial and scheduling edits.
func recordUpdate(ctx context.Context, r *entity.Order, data do.Order, kind domain.EventType, note string, customerID int64, operator string) error {
	to := r.Status
	if data.Status != nil {
		status, ok := data.Status.(domain.Status)
		if !ok {
			return domain.Invalid()
		}
		to = string(status)
	}
	event := do.OrderEvent{OrderId: r.Id, EventKey: string(kind) + ":" + strconv.Itoa(r.Version+1), EventType: kind, FromStatus: r.Status, ToStatus: to, Note: note}
	if kind == domain.EventAssigned {
		factoryID, ok := data.FactoryId.(int64)
		if !ok || factoryID <= 0 {
			return domain.Invalid()
		}
		detail, err := json.Marshal(assignmentDetail{FromFactoryID: r.FactoryId, ToFactoryID: factoryID})
		if err != nil {
			return domain.Invalid()
		}
		event.Detail = string(detail)
	}
	return appendEvent(ctx, event, customerID, operator)
}

// refund creates only the original successful payment's full amount; it cannot allocate a second refund record.
func refund(ctx context.Context, r *entity.Order, reasonType domain.RefundReason, reason string) error {
	var events []*entity.OrderEvent
	if err := dao.OrderEvent.Ctx(ctx).Fields(dao.OrderEvent.Columns().EventKey).Where(do.OrderEvent{OrderId: r.Id, EventType: domain.EventPaid}).WhereLike(dao.OrderEvent.Columns().EventKey, "paid:%").Limit(2).Scan(&events); err != nil {
		return domain.Database(err)
	}
	if len(events) != 1 {
		return domain.Conflict()
	}
	number, ok := strings.CutPrefix(events[0].EventKey, "paid:")
	if !ok || number == "" {
		return domain.Conflict()
	}
	var p *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: r.Id, PaymentNo: number, Status: domain.Success}).LockUpdate().Scan(&p); err != nil {
		return domain.Database(err)
	}
	if p == nil || p.AmountFen != r.TotalAmountFen {
		return domain.Conflict()
	}
	no, err := domain.Number("R")
	if err != nil {
		return err
	}
	if _, err = dao.Refund.Ctx(ctx).Data(do.Refund{OrderId: r.Id, PaymentId: p.Id, RefundNo: no, AmountFen: p.AmountFen, ReasonType: reasonType, Reason: reason}).Insert(); err != nil {
		return domain.Database(err)
	}
	return nil
}

// Review shares the exact same row lock used by customer refund requests.
func (s *serviceImpl) Review(ctx context.Context, id int64, version int, approve bool, note string) error {
	u, err := s.access.Operator(ctx, "l3dp:orders:review")
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if !approve && note == "" {
		return domain.Invalid()
	}
	err = dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if r.Version != version || r.Status != string(domain.PendingReview) || r.ReviewStatus != string(domain.ReviewPending) {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		data := do.Order{ReviewedAt: &now, ReviewedBy: u, ReviewNote: note, ReviewStatus: domain.ReviewApproved, Status: domain.PendingProduction}
		event := domain.EventReviewApproved
		if !approve {
			if err = refund(ctx, r, domain.RefundReviewRejected, note); err != nil {
				return err
			}
			data.ReviewStatus = domain.ReviewRejected
			data.Status = domain.Refunding
			event = domain.EventReviewRejected
		}
		return update(ctx, r, data, event, note, 0, u)
	})
	if err == nil && !approve {
		s.payments.EnqueueRefund(ctx, id)
	}
	return err
}

// RequestRefund replays an existing valid refund but never recreates qualification after review approval.
func (s *serviceImpl) RequestRefund(ctx context.Context, id int64, note string) error {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = "客户审图前取消"
	}
	created := false
	err = dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if r.CustomerId != cid {
			return domain.NotFound()
		}
		if (r.Status == string(domain.Refunding) || r.Status == string(domain.Refunded)) && r.ReviewStatus != string(domain.ReviewApproved) {
			return nil
		}
		if r.Status != string(domain.PendingReview) || r.ReviewStatus != string(domain.ReviewPending) {
			return domain.Conflict()
		}
		if err = refund(ctx, r, domain.RefundBeforeReview, note); err != nil {
			return err
		}
		if err = update(ctx, r, do.Order{Status: domain.Refunding}, domain.EventRefundRequested, note, cid, ""); err != nil {
			return err
		}
		created = true
		return s.activity.Record(ctx, id)
	})
	if err == nil && created {
		s.payments.EnqueueRefund(ctx, id)
	}
	return err
}

// Assign keeps current factory information on the order and uses events for the change history.
func (s *serviceImpl) Assign(ctx context.Context, id int64, version int, factoryID int64, note string) error {
	u, err := s.access.Operator(ctx, "l3dp:orders:write")
	if err != nil {
		return err
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if r.Version != version || r.Status != string(domain.PendingProduction) {
			return domain.Conflict()
		}
		var factory *entity.Factory
		if err = dao.Factory.Ctx(ctx).Where(do.Factory{Id: factoryID, Status: domain.Active}).Scan(&factory); err != nil {
			return domain.Database(err)
		}
		if factory == nil {
			return domain.NotFound()
		}
		now := time.Now().UTC()
		return update(ctx, r, do.Order{FactoryId: factoryID, AssignedAt: &now}, domain.EventAssigned, note, 0, u)
	})
}

// Progress permits only the two operator production transitions, with explicit required timestamps.
func (s *serviceImpl) Progress(ctx context.Context, id int64, version int, target string) error {
	u, err := s.access.Operator(ctx, "l3dp:orders:write")
	if err != nil {
		return err
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if r.Version != version {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		switch domain.Status(target) {
		case domain.Producing:
			if r.Status != string(domain.PendingProduction) || r.FactoryId == 0 {
				return domain.Conflict()
			}
			return update(ctx, r, do.Order{Status: domain.Producing, ProductionStartedAt: &now}, domain.EventPrinting, "", 0, u)
		case domain.PendingShipment:
			if r.Status != string(domain.Producing) {
				return domain.Conflict()
			}
			return update(ctx, r, do.Order{Status: domain.PendingShipment, ProductionFinishedAt: &now}, domain.EventReady, "", 0, u)
		default:
			return domain.Invalid()
		}
	})
}

// Complete requires verified signature, then records the customer's or operator's explicit confirmation.
func (s *serviceImpl) Complete(ctx context.Context, id int64, version int, view View) error {
	var cid int64
	var operator string
	var err error
	if view == Platform {
		operator, err = s.access.Operator(ctx, "l3dp:orders:write")
	} else if view == Customer {
		cid, err = s.access.Customer(ctx)
	} else {
		return domain.Denied()
	}
	if err != nil {
		return err
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if view == Customer && r.CustomerId != cid {
			return domain.NotFound()
		}
		if r.Status == string(domain.Completed) {
			return nil
		}
		if r.Version != version || r.Status != string(domain.Shipped) || r.DeliveredAt == nil {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		if err = update(ctx, r, do.Order{Status: domain.Completed, CompletedAt: &now}, domain.EventCompleted, "", cid, operator); err != nil {
			return err
		}
		if view == Customer {
			return s.activity.Record(ctx, id)
		}
		return nil
	})
}

// CancelUnpaid refuses to cancel while a payment is live or externally uncertain.
func (s *serviceImpl) CancelUnpaid(ctx context.Context, id int64, view View) error {
	var cid int64
	var operator string
	var err error
	if view == Platform {
		operator, err = s.access.Operator(ctx, "l3dp:orders:write")
	} else if view == Customer {
		cid, err = s.access.Customer(ctx)
	} else {
		return domain.Denied()
	}
	if err != nil {
		return err
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if view == Customer && r.CustomerId != cid {
			return domain.NotFound()
		}
		if r.Status == string(domain.Cancelled) {
			return nil
		}
		if r.Status != string(domain.PendingPainting) && (r.Status != string(domain.PendingPayment) || !domain.PaymentDeadline(r.CreatedAt, r.PaintingQuotedAt, r.PaymentExpiresAt).After(time.Now())) {
			return domain.Conflict()
		}
		n, err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).Count()
		if err != nil {
			return domain.Database(err)
		}
		if n > 0 {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		if err = update(ctx, r, do.Order{Status: domain.Cancelled, CancelledAt: &now}, domain.EventCancelled, "", cid, operator); err != nil {
			return err
		}
		if view == Customer {
			return s.activity.Record(ctx, id)
		}
		return nil
	})
}

// QuotePainting adds only the platform-approved fee. The original goods and commission basis stay frozen.
func (s *serviceImpl) QuotePainting(ctx context.Context, id int64, version int, amountFen int64) error {
	operator, err := s.access.Operator(ctx, "l3dp:orders:review")
	if err != nil {
		return err
	}
	if id <= 0 || version < 0 || amountFen <= 0 || amountFen > pricing.MaxFeeFen {
		return domain.Invalid()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		r, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if !r.Painting || r.Status != string(domain.PendingPainting) || r.Version != version || r.PaintingQuotedAt != nil || r.PaidAt != nil {
			return domain.Conflict()
		}
		if r.TotalAmountFen > math.MaxInt64-amountFen {
			return domain.Invalid()
		}
		now := time.Now().UTC()
		expiry := now.Add(domain.PaymentWindow)
		return update(ctx, r, do.Order{Status: domain.PendingPayment, PaintingAmountFen: amountFen, PaintingQuotedAt: &now, PaymentExpiresAt: &expiry, TotalAmountFen: r.TotalAmountFen + amountFen}, domain.EventPaintingQuoted, "", 0, operator)
	})
}
