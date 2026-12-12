// This file wakes committed gateway work. Database rows, not the local pool, own retries.

package payment

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/grpool"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// recoveryBudget bounds each independent scan and leaves headroom before a claimed refund can be reclaimed.
const recoveryBudget = 45 * time.Second

// livePaymentStates matches the unique open attempt per order.
var livePaymentStates = []domain.Status{domain.Created, domain.Waiting, domain.Unknown}

// isDemoPayment prevents manually triggered operations on placeholder references as well as fixture numbers.
func isDemoPayment(p *entity.Payment) bool {
	return domain.IsDemoNumber(p.PaymentNo) || domain.IsDemoNumber(p.PrepayReference) || domain.IsDemoNumber(p.ProviderTradeNo)
}

// enqueue never inherits HTTP cancellation, credentials or a parent transaction. A caller-owned
// transaction may still roll back, so its work is left to the durable scanner after commit.
func (s *serviceImpl) enqueue(ctx context.Context, orderID int64, run func(context.Context, int64) error) {
	if gdb.TXFromCtx(ctx, dao.Order.Group()) != nil {
		return
	}
	select {
	case s.immediateSlots <- struct{}{}:
	default:
		logger.Warningf(ctx, "l3dp payment work deferred to recovery order=%d", orderID)
		return
	}
	err := grpool.AddWithRecover(gctx.New(), func(worker context.Context) {
		defer func() { <-s.immediateSlots }()
		task, cancel := context.WithTimeout(worker, recoveryBudget)
		defer cancel()
		if err := run(task, orderID); err != nil {
			logger.Warningf(worker, "l3dp payment work requires recovery order=%d", orderID)
		}
	}, func(worker context.Context, _ error) {
		logger.Errorf(worker, "l3dp payment worker panicked order=%d", orderID)
	})
	if err != nil {
		<-s.immediateSlots
		logger.Warningf(ctx, "l3dp payment submission failed order=%d", orderID)
	}
}

// EnqueueRefund accepts only a persisted order identity after the owner has authorized and committed a refund.
func (s *serviceImpl) EnqueueRefund(ctx context.Context, orderID int64) {
	s.enqueue(ctx, orderID, s.dispatchRefund)
}

// dispatchRefund leaves all previously dispatched or terminal requests to their existing state machine.
func (s *serviceImpl) dispatchRefund(ctx context.Context, orderID int64) error {
	var row *entity.Refund
	if err := dao.Refund.Ctx(ctx).Where(do.Refund{OrderId: orderID, Status: domain.ReviewPending}).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil {
		return nil
	}
	return s.processRefund(ctx, row)
}

// closeOutstanding is only scheduled after accepting a late payment, when another payable attempt may exist.
func (s *serviceImpl) closeOutstanding(ctx context.Context, orderID int64) error {
	var row *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: orderID}).WhereIn("status", livePaymentStates).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil {
		return nil
	}
	_, err := s.closeAttempt(ctx, row)
	return err
}
