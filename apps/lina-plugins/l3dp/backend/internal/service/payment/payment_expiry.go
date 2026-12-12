// This file expires unpaid commercial orders only after all original provider attempts are confirmed closed.
// The scheduler owns this internal system path; customer-facing cancellation retains its existing authorization boundary.

package payment

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// expireDue also uses the status/creation index for older orders that have no stored deadline.
func (s *serviceImpl) expireDue(ctx context.Context, limit int) error {
	now := utcNow()
	var rows []*entity.Order
	if err := dao.Order.Ctx(ctx).Fields("id").Where(do.Order{Status: domain.PendingPayment}).
		Where("(payment_expires_at <= ? OR (payment_expires_at IS NULL AND created_at <= ?))", now, now.Add(-domain.PaymentWindow)).
		OrderAsc("created_at").OrderAsc("id").Limit(limit).Scan(&rows); err != nil {
		return domain.Database(err)
	}
	var failures []error
	for _, row := range rows {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		if err := s.expireOrder(ctx, row.Id); err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp expired payment reconciliation failed order=%d", row.Id)
		}
	}
	return errors.Join(failures...)
}

// expireOrder performs remote work before the final order-first transaction and retains original merchant numbers.
func (s *serviceImpl) expireOrder(ctx context.Context, id int64) error {
	var attempts []*entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).OrderAsc("id").Limit(10).Scan(&attempts); err != nil {
		return domain.Database(err)
	}
	for _, attempt := range attempts {
		closed, err := s.closeAttempt(ctx, attempt)
		if err != nil {
			return err
		}
		if !closed {
			return nil
		}
	}
	return markExpired(ctx, id)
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
		deadline := domain.PaymentDeadline(order.CreatedAt, order.PaymentExpiresAt)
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
