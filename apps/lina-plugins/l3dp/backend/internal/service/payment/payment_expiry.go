// This file expires unpaid commercial orders only after all original provider attempts are confirmed closed.
// The scheduler owns this internal system path; customer-facing cancellation retains its existing authorization boundary.

package payment

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// overdueOrders defines the same indexed cutoff for local expiry, remote closure and regular polling.
func overdueOrders(ctx context.Context, now time.Time) *gdb.Model {
	return dao.Order.Ctx(ctx).As("o").Fields("o.id").Where("o.status", domain.PendingPayment).
		Where("(o.payment_expires_at <= ? OR COALESCE(o.painting_quoted_at, o.created_at) <= ?)", now, now.Add(-domain.PaymentWindow))
}

// ProcessExpired gives local-only orders a full batch before any gateway work.
func (s *serviceImpl) ProcessExpired(ctx context.Context, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, recoveryBudget)
	defer cancel()
	limit = min(max(limit, 1), 100)
	now := utcNow()
	var rows []*entity.Order
	blocking := dao.Payment.Ctx(ctx).As("p").Fields("p.id").Where("p.order_id = o.id").
		WhereIn("p.status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success})
	if err := overdueOrders(ctx, now).WhereNotExists(blocking).
		OrderAsc("o.created_at").OrderAsc("o.id").Limit(limit).Scan(&rows); err != nil {
		return domain.Database(err)
	}
	var failures []error
	for _, row := range rows {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		if err := markExpired(ctx, row.Id); err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp expired payment reconciliation failed order=%d", row.Id)
		}
	}
	// The first expiry check may precede the next routine poll. Subsequent checks
	// respect backoff, and the unique live-attempt index limits each order to one row.
	var attempts []*entity.Payment
	if err := dao.Payment.Ctx(ctx).As("p").Fields("p.*").WhereIn("p.status", livePaymentStates).
		WhereIn("p.order_id", overdueOrders(ctx, now)).
		Where("(p.next_action_at <= ? OR p.attempt_count = 0)", now).
		OrderAsc("p.next_action_at").OrderAsc("p.id").Limit(limit).Scan(&attempts); err != nil {
		return errors.Join(append(failures, domain.Database(err))...)
	}
	// Reserve time to persist the retry even when the last request runs out of time.
	deadline, _ := ctx.Deadline()
	remote, stop := context.WithDeadline(ctx, deadline.Add(-time.Second))
	defer stop()
	for _, attempt := range attempts {
		if remote.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(remote.Err()))...)
		}
		if creatingPayment(attempt) {
			continue
		}
		closed, err := s.closeAttempt(remote, attempt)
		if closed && err == nil {
			err = markExpired(ctx, attempt.OrderId)
		} else if dbErr := s.recoveryAttempt(ctx, attempt, time.Time{}, err); dbErr != nil {
			err = errors.Join(err, dbErr)
		}
		if err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp expired payment reconciliation failed order=%d", attempt.OrderId)
		}
	}
	return errors.Join(failures...)
}

// markExpired rechecks the deadline, unpaid state and all attempts under the commercial lock before writing one system event.
func markExpired(ctx context.Context, id int64) error {
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil {
			return domain.NotFound()
		}
		deadline := domain.PaymentDeadline(order.CreatedAt, order.PaintingQuotedAt, order.PaymentExpiresAt)
		if order.Status != string(domain.PendingPayment) || order.PaidAt != nil || order.PaidAmountFen != 0 || deadline.After(utcNow()) {
			return nil
		}
		open, err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).Count()
		if err != nil {
			return domain.Database(err)
		}
		if open != 0 {
			return domain.Conflict()
		}
		if _, err = dao.Order.Ctx(ctx).Where(do.Order{Id: id, Version: order.Version}).Data(do.Order{Status: domain.Expired, PaymentExpiresAt: &deadline, Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		if _, err = dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: id, EventKey: string(domain.EventPaymentExpired), EventType: domain.EventPaymentExpired, FromStatus: domain.PendingPayment, ToStatus: domain.Expired, ActorType: domain.ActorSystem}).Insert(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
