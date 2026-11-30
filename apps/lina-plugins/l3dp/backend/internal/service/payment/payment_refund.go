// This file reconciles full refunds and bounded recovery work from persisted business records.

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
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// ApplyRefund verifies original payment correlation and prevents terminal state from regressing on retries.
func (s *serviceImpl) ApplyRefund(ctx context.Context, result integration.RefundResult) error {
	var found *entity.Refund
	if err := dao.Refund.Ctx(ctx).Where(do.Refund{RefundNo: result.Number}).Scan(&found); err != nil {
		return domain.Database(err)
	}
	if found == nil {
		return domain.NotFound()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var o *entity.Order
		var r *entity.Refund
		var p *entity.Payment
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: found.OrderId}).LockUpdate().Scan(&o); err != nil {
			return domain.Database(err)
		}
		if err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: found.Id}).LockUpdate().Scan(&r); err != nil {
			return domain.Database(err)
		}
		if r == nil || o == nil {
			return domain.NotFound()
		}
		if err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: r.PaymentId}).Scan(&p); err != nil {
			return domain.Database(err)
		}
		if p == nil || p.Status != string(domain.Success) || result.PaymentNumber != p.PaymentNo || result.AmountFen != r.AmountFen || r.AmountFen != p.AmountFen || o.ReviewStatus == string(domain.ReviewApproved) {
			return domain.Conflict()
		}
		if r.Status == string(domain.Success) {
			if result.State == string(domain.Success) && r.ProviderRefundNo != result.RefundID {
				return domain.Conflict()
			}
			return nil
		}
		if o.Status != string(domain.Refunding) {
			return domain.Conflict()
		}
		switch domain.Status(result.State) {
		case domain.Success:
			at := result.RefundedAt
			if at.IsZero() || result.RefundID == "" {
				return domain.Invalid()
			}
			at = at.UTC()
			if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: domain.Success, ProviderRefundNo: result.RefundID, RefundedAt: &at, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: o.Id, Version: o.Version}).Data(do.Order{Status: domain.Refunded, RefundedAt: &at, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			if _, err := dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: o.Id, EventKey: "refunded:" + r.RefundNo, EventType: domain.EventRefunded, FromStatus: o.Status, ToStatus: domain.Refunded, ActorType: domain.ActorSystem}).Insert(); err != nil {
				return domain.Database(err)
			}
			return nil
		case domain.Processing, domain.Unknown, domain.Failed:
			if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: domain.Status(result.State), ProviderRefundNo: result.RefundID, NextActionAt: timePointer(utcNow().Add(time.Minute))}).Update(); err != nil {
				return domain.Database(err)
			}
			return nil
		default:
			return domain.Conflict()
		}
	})
}

// ProcessPending scans fixed-size business queues; every record keeps its own external idempotency key.
func (s *serviceImpl) ProcessPending(ctx context.Context, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	limit = min(max(limit, 1), 100)
	var failures []error
	if err := s.expireDue(ctx, limit); err != nil {
		failures = append(failures, err)
	}
	if ctx.Err() != nil {
		return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
	}
	var payments []*entity.Payment
	if err := dao.Payment.Ctx(ctx).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown}).WhereLTE("next_action_at", utcNow()).OrderAsc("next_action_at").OrderAsc("id").Limit(limit).Scan(&payments); err != nil {
		return domain.Database(err)
	}
	for _, p := range payments {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		result, err := s.remote.QueryPayment(ctx, p.PaymentNo)
		if err == nil {
			err = s.ApplyPayment(ctx, result)
		}
		if dbErr := s.recoveryAttempt(ctx, p.Id, false, err); dbErr != nil {
			return dbErr
		}
		if err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp payment recovery failed payment=%s", p.PaymentNo)
		}
	}
	var refunds []*entity.Refund
	if err := dao.Refund.Ctx(ctx).WhereIn("status", []domain.Status{domain.ReviewPending, domain.Processing, domain.Unknown, domain.Failed}).WhereLTE("next_action_at", utcNow()).OrderAsc("next_action_at").OrderAsc("id").Limit(limit).Scan(&refunds); err != nil {
		return domain.Database(err)
	}
	for _, r := range refunds {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		err := s.processRefund(ctx, r)
		if dbErr := s.recoveryAttempt(ctx, r.Id, true, err); dbErr != nil {
			return dbErr
		}
		if err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp refund recovery failed refund=%s", r.RefundNo)
		}
	}
	return errors.Join(failures...)
}

// processRefund uses create only for an undispatched refund; unknown results are queried under the original number.
func (s *serviceImpl) processRefund(ctx context.Context, r *entity.Refund) error {
	var p *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: r.PaymentId, Status: domain.Success}).Scan(&p); err != nil {
		return domain.Database(err)
	}
	if p == nil {
		return domain.Conflict()
	}
	var result integration.RefundResult
	var err error
	if r.Status == string(domain.ReviewPending) || r.Status == string(domain.Failed) {
		if _, err = dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: domain.Unknown}).Update(); err != nil {
			return domain.Database(err)
		}
		result, err = s.remote.Refund(ctx, integration.RefundRequest{Number: r.RefundNo, PaymentNumber: p.PaymentNo, AmountFen: r.AmountFen, Reason: r.Reason})
	} else {
		result, err = s.remote.QueryRefund(ctx, r.RefundNo)
	}
	if err != nil {
		return err
	}
	return s.ApplyRefund(ctx, result)
}

// recoveryAttempt stores only safe operator diagnostics; request/response secrets never enter the database.
func (s *serviceImpl) recoveryAttempt(ctx context.Context, id int64, isRefund bool, attemptErr error) error {
	now := utcNow()
	next := now.Add(time.Minute)
	message := ""
	if attemptErr != nil {
		message = "第三方处理未完成，请检查集成配置及查询结果"
		next = now.Add(5 * time.Minute)
	}
	if isRefund {
		if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: id}).Data(do.Refund{AttemptCount: gdb.Raw("attempt_count + 1"), LastAttemptAt: &now, NextActionAt: &next, LastError: message}).Update(); err != nil {
			return domain.Database(err)
		}
	} else {
		if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: id}).Data(do.Payment{AttemptCount: gdb.Raw("attempt_count + 1"), LastAttemptAt: &now, NextActionAt: &next, LastError: message}).Update(); err != nil {
			return domain.Database(err)
		}
	}
	return nil
}
