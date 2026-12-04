// This file reconciles full refunds and bounded recovery work from persisted business records.

package payment

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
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
		return s.observeExternalRefund(ctx, result)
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
		if p == nil || p.Status != string(domain.Success) || !refundPaymentMatches(result, p) || result.AmountFen != r.AmountFen || r.AmountFen != p.AmountFen || o.ReviewStatus == string(domain.ReviewApproved) {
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
		case domain.Created, domain.ReviewPending, domain.Processing, domain.Unknown, domain.Failed:
			state := domain.Status(result.State)
			if state == domain.Created {
				state = domain.Unknown
			}
			message := ""
			if result.State == string(domain.Failed) {
				message = "支付平台确认退款失败，原退款号不会重新执行，请平台人工核对"
			}
			if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: state, ProviderRefundNo: result.RefundID, LastError: message, NextActionAt: timePointer(utcNow().Add(time.Minute))}).Update(); err != nil {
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
		if bizerr.Is(err, domain.CodeNotFound) && (p.Status == string(domain.Created) || p.Status == string(domain.Unknown)) {
			err = s.recoverMissingPayment(ctx, p)
		} else if err == nil {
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

// recoverMissingPayment never creates a remote order for an already-expired or cancelled commercial order.
// Query absence is scoped by the protocol owner; known provider references still require real closure.
func (s *serviceImpl) recoverMissingPayment(ctx context.Context, p *entity.Payment) error {
	var order *entity.Order
	if err := dao.Order.Ctx(ctx).Fields("status,payment_expires_at").Where(do.Order{Id: p.OrderId}).Scan(&order); err != nil {
		return domain.Database(err)
	}
	if order == nil {
		return domain.NotFound()
	}
	if order.Status != string(domain.PendingPayment) || (order.PaymentExpiresAt != nil && !order.PaymentExpiresAt.After(utcNow())) {
		_, err := closeMissingAttempt(ctx, p)
		return err
	}
	_, err := s.createAttempt(ctx, p, "")
	return err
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
	if r.Status == string(domain.ReviewPending) {
		claimed, claimErr := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id, Status: domain.ReviewPending, Version: r.Version}).Data(do.Refund{Status: domain.Unknown, Version: gdb.Raw("version + 1")}).Update()
		if claimErr != nil {
			return domain.Database(claimErr)
		}
		changed, claimErr := claimed.RowsAffected()
		if claimErr != nil {
			return domain.Database(claimErr)
		}
		if changed != 1 {
			return nil
		}
		result, err = s.remote.Refund(ctx, integration.RefundRequest{Number: r.RefundNo, PaymentNumber: p.PaymentNo, AmountFen: r.AmountFen, Reason: r.Reason})
	} else {
		result, err = s.remote.QueryRefund(ctx, r.RefundNo)
	}
	if err != nil && r.Status == string(domain.Unknown) && bizerr.Is(err, domain.CodeNotFound) {
		// This exact refund number was reserved locally before dispatch. A confirmed missing same-app order is retried under that same idempotency key.
		result, err = s.remote.Refund(ctx, integration.RefundRequest{Number: r.RefundNo, PaymentNumber: p.PaymentNo, AmountFen: r.AmountFen, Reason: r.Reason})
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
	var message any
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

// refundPaymentMatches accepts callback gateway correlation or a query's verified merchant payment number, never an absent association.
func refundPaymentMatches(result integration.RefundResult, p *entity.Payment) bool {
	if result.PaymentNumber == "" && result.PaymentID == "" {
		return false
	}
	return (result.PaymentNumber == "" || result.PaymentNumber == p.PaymentNo) && (result.PaymentID == "" || result.PaymentID == p.ProviderTradeNo)
}

// observeExternalRefund acknowledges a verified platform-assisted refund only for a known successful payment.
// Its commercial meaning is not defined by this product; retain an operator warning without inventing a local refund or changing settlement facts.
func (s *serviceImpl) observeExternalRefund(ctx context.Context, result integration.RefundResult) error {
	if !strings.HasPrefix(result.Number, "ADM") || result.PaymentID == "" || result.RefundID == "" || result.AmountFen <= 0 {
		return domain.NotFound()
	}
	var p *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{ProviderTradeNo: result.PaymentID, Status: domain.Success}).Scan(&p); err != nil {
		return domain.Database(err)
	}
	if p == nil || result.AmountFen > p.AmountFen {
		return domain.NotFound()
	}
	if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{LastError: "收到支付平台协助退款通知，请人工核对；本系统订单、退款及周结事实未自动修改"}).Update(); err != nil {
		return domain.Database(err)
	}
	logger.Warningf(ctx, "l3dp external assisted refund needs reconciliation payment=%s refund=%s", p.PaymentNo, result.Number)
	return nil
}
