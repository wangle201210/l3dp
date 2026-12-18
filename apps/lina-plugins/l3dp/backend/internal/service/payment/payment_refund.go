// This file reconciles full refunds and bounded recovery work from persisted business records.

package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	if result.RefundID == "" || result.Number == "" {
		return domain.Invalid()
	}
	var found *entity.Refund
	if err := dao.Refund.Ctx(ctx).Where("refund_no = ? OR resolution_refund_no = ?", result.Number, result.Number).Scan(&found); err != nil {
		return domain.Database(err)
	}
	if found == nil {
		return s.observeExternalRefund(ctx, result)
	}
	var idConflict bool
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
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
		// An assisted refund has its own merchant number and gateway ID. A delayed
		// observation of the original request must not replace that resolution.
		boundNumber := r.RefundNo
		if r.ResolutionRefundNo != "" {
			boundNumber = r.ResolutionRefundNo
		}
		if result.Number == boundNumber && r.ProviderRefundNo != "" && result.RefundID != r.ProviderRefundNo {
			idConflict = true
			fingerprint := sha256.Sum256([]byte(result.Number + "\x00" + result.RefundID))
			note := fmt.Sprintf("退款商户单号 %s 的三润退款号与原记录不符，请人工核对。\n原三润退款号 %s\n本次三润退款号 %s", result.Number, r.ProviderRefundNo, result.RefundID)
			return refundEvent(ctx, o, r, domain.EventRefundAttention, "refund-id-conflict:"+hex.EncodeToString(fingerprint[:]), note, "", result)
		}
		if r.Status == string(domain.Success) {
			if result.State == string(domain.Success) && result.Number != boundNumber {
				fingerprint := sha256.Sum256([]byte(result.RefundID))
				return refundEvent(ctx, o, r, domain.EventRefundAttention, "refund-attention:"+hex.EncodeToString(fingerprint[:]), "人工核对完成后收到另一笔退款成功，请平台核对是否重复退款", "", result)
			}
			return nil
		}
		if o.Status != string(domain.Refunding) {
			return domain.Conflict()
		}
		if r.Status == string(domain.Failed) && result.State != string(domain.Success) {
			return nil
		}
		switch domain.Status(result.State) {
		case domain.Success:
			return finishRefund(ctx, o, r, result, "", "")
		case domain.Created, domain.ReviewPending, domain.Processing, domain.Unknown, domain.Failed:
			return recordRefundProgress(ctx, o, r, result)
		default:
			return domain.Conflict()
		}
	})
	// Commit the private, replay-safe warning before rejecting the conflicting observation.
	if err == nil && idConflict {
		return domain.Conflict()
	}
	return err
}

// recordRefundProgress applies a validated gateway observation under the caller's order and refund locks.
func recordRefundProgress(ctx context.Context, o *entity.Order, r *entity.Refund, result integration.RefundResult) error {
	state := domain.Status(result.State)
	// Only an undispatched local request may be pending. Earlier gateway
	// observations cannot demote a processing refund or defer its next poll.
	if state == domain.Created || state == domain.ReviewPending {
		state = domain.Unknown
	}
	if r.Status == string(domain.Processing) && state == domain.Unknown {
		return nil
	}
	if r.Status == string(state) && r.ProviderRefundNo == result.RefundID && r.LastError == "" {
		return nil
	}
	message := ""
	if result.State == string(domain.Failed) {
		message = "支付平台确认退款失败，原退款号不会重新执行，请平台人工核对"
	}
	// The worker already reserved the next poll before dispatch. A callback
	// must not slide that deadline, even when it clears a previous error.
	if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: state, ProviderRefundNo: result.RefundID, LastError: message, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	if state == domain.Failed {
		return refundEvent(ctx, o, r, domain.EventRefundFailed, "refund-failed:"+r.RefundNo, message, "", result)
	}
	return nil
}

// ProcessPending excludes overdue orders before pagination. Their attempts belong to ProcessExpired.
func (s *serviceImpl) ProcessPending(ctx context.Context, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, recoveryBudget)
	defer cancel()
	limit = min(max(limit, 1), 100)
	var failures []error
	var payments []*entity.Payment
	now := utcNow()
	if err := dao.Payment.Ctx(ctx).As("p").Fields("p.*").WhereIn("p.status", livePaymentStates).
		WhereLTE("p.next_action_at", now).
		WhereNotExists(overdueOrders(ctx, now).Where("o.id = p.order_id")).
		OrderAsc("p.next_action_at").OrderAsc("p.id").Limit(limit).Scan(&payments); err != nil {
		return domain.Database(err)
	}
	// A zero deadline means only closure is allowed (for example after a missed
	// post-commit wake-up). Resolve all deadlines with the existing batch read.
	deadlines := make(map[int64]time.Time, len(payments))
	if len(payments) > 0 {
		ids := make([]int64, 0, len(payments))
		for _, p := range payments {
			ids = append(ids, p.OrderId)
		}
		var orders []*entity.Order
		if err := dao.Order.Ctx(ctx).Fields("id,created_at,painting_quoted_at,payment_expires_at").WhereIn("id", ids).Where(do.Order{Status: domain.PendingPayment}).Scan(&orders); err != nil {
			return domain.Database(err)
		}
		for _, order := range orders {
			deadlines[order.Id] = domain.PaymentDeadline(order.CreatedAt, order.PaintingQuotedAt, order.PaymentExpiresAt)
		}
	}
	for _, p := range payments {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		if creatingPayment(p) {
			continue
		}
		var err error
		deadline := deadlines[p.OrderId]
		if deadline.IsZero() {
			_, err = s.closeAttempt(ctx, p)
		} else if !deadline.After(utcNow()) {
			continue // Expired while another row was being polled. Leave it due for ProcessExpired.
		} else {
			var result integration.PaymentResult
			result, err = s.gateway(Channel(p.Channel)).QueryPayment(ctx, p.PaymentNo)
			if bizerr.Is(err, domain.CodeNotFound) && (p.Status == string(domain.Created) || p.Status == string(domain.Unknown)) {
				err = s.recoverMissingPayment(ctx, p)
			} else if err == nil && result.Number != p.PaymentNo {
				err = domain.Conflict()
			} else if err == nil {
				err = s.ApplyPayment(ctx, result)
			}
		}
		if dbErr := s.recoveryAttempt(ctx, p, deadline, err); dbErr != nil {
			return dbErr
		}
		if err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp payment recovery failed payment=%s", p.PaymentNo)
		}
	}
	return errors.Join(failures...)
}

// ProcessRefunds runs even if payment expiration or polling exhausts the entire payment deadline.
func (s *serviceImpl) ProcessRefunds(ctx context.Context, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, recoveryBudget)
	defer cancel()
	limit = min(max(limit, 1), 100)
	var (
		refunds  []*entity.Refund
		failures []error
	)
	if err := dao.Refund.Ctx(ctx).WhereIn("status", []domain.Status{domain.ReviewPending, domain.Processing, domain.Unknown}).WhereLTE("next_action_at", utcNow()).OrderAsc("next_action_at").OrderAsc("id").Limit(limit).Scan(&refunds); err != nil {
		return domain.Database(err)
	}
	for _, r := range refunds {
		if ctx.Err() != nil {
			return errors.Join(append(failures, domain.Unavailable(ctx.Err()))...)
		}
		if err := s.processRefund(ctx, r); err != nil {
			failures = append(failures, err)
			logger.Warningf(ctx, "l3dp refund recovery failed refund=%s", r.RefundNo)
		}
	}
	return errors.Join(failures...)
}

// recoverMissingPayment never creates a remote order for an already-expired or cancelled commercial order.
// Query absence is scoped by the protocol owner; known provider references still require real closure.
func (s *serviceImpl) recoverMissingPayment(ctx context.Context, p *entity.Payment) error {
	// A contradictory lookup cannot justify recreating an acknowledged payment.
	// Keep polling the original number without changing customer credential requests.
	if p.PrepayReference != "" || p.ProviderTradeNo != "" {
		return domain.Unavailable(nil)
	}
	// A one-use payer code cannot be replayed by a background worker.
	if Channel(p.Channel) == integration.ChannelJSAPI {
		_, err := closeMissingAttempt(ctx, p)
		return err
	}
	var order *entity.Order
	if err := dao.Order.Ctx(ctx).Fields("status,created_at,painting_quoted_at,payment_expires_at").Where(do.Order{Id: p.OrderId}).Scan(&order); err != nil {
		return domain.Database(err)
	}
	if order == nil {
		return domain.NotFound()
	}
	if order.Status != string(domain.PendingPayment) || !domain.PaymentDeadline(order.CreatedAt, order.PaintingQuotedAt, order.PaymentExpiresAt).After(utcNow()) {
		_, err := closeMissingAttempt(ctx, p)
		return err
	}
	request, err := s.remote.PreparePayment(ctx)
	if err != nil {
		return err
	}
	_, err = s.createAttempt(ctx, p, request)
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
	// Advance the durable deadline and version together before any remote I/O. This
	// also covers unknown/query claims, including overlapping jobs on another node.
	now := utcNow()
	state := domain.Status(r.Status)
	if state == domain.ReviewPending {
		state = domain.Unknown
	}
	claimed, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id, Status: r.Status, Version: r.Version}).
		WhereLTE("next_action_at", now).Data(do.Refund{
		Status: state, NextActionAt: timePointer(now.Add(time.Minute)), Version: gdb.Raw("version + 1"),
		LastAttemptAt: &now, AttemptCount: gdb.Raw("attempt_count + 1"),
	}).Update()
	if err != nil {
		return domain.Database(err)
	}
	changed, err := claimed.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if changed != 1 {
		return nil
	}
	var (
		result  integration.RefundResult
		version = r.Version + 1
		request = integration.RefundRequest{Number: r.RefundNo, PaymentNumber: p.PaymentNo, AmountFen: r.AmountFen, Reason: r.Reason}
	)
	if r.Status == string(domain.ReviewPending) {
		result, err = s.gateway(Channel(p.Channel)).Refund(ctx, request)
	} else {
		result, err = s.gateway(Channel(p.Channel)).QueryRefund(ctx, r.RefundNo)
	}
	if r.Status == string(domain.Unknown) && r.ProviderRefundNo == "" && bizerr.Is(err, domain.CodeNotFound) {
		// A callback may have arrived while the lookup was in flight. Reclaim
		// only this unchanged, unacknowledged request before resending its number.
		retry, dbErr := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id, Status: domain.Unknown, Version: version}).
			Where("(provider_refund_no IS NULL OR provider_refund_no = '')").
			Data(do.Refund{Version: gdb.Raw("version + 1")}).Update()
		if dbErr != nil {
			return domain.Database(dbErr)
		}
		changed, dbErr := retry.RowsAffected()
		if dbErr != nil {
			return domain.Database(dbErr)
		}
		if changed != 1 {
			return nil
		}
		version++
		result, err = s.gateway(Channel(p.Channel)).Refund(ctx, request)
	}
	if err != nil {
		if _, dbErr := dao.Refund.Ctx(ctx).Where(do.Refund{Id: r.Id, Version: version}).Data(do.Refund{
			LastError: "第三方处理未完成，请检查集成配置及查询结果",
		}).Update(); dbErr != nil {
			return errors.Join(err, domain.Database(dbErr))
		}
		return err
	}
	if result.Number != r.RefundNo {
		return domain.Conflict()
	}
	return s.ApplyRefund(ctx, result)
}

// recoveryAttempt caps routine polling at the commercial deadline. Close attempts
// have no such cutoff and retain their own backoff even if an older poll returns late.
func (s *serviceImpl) recoveryAttempt(ctx context.Context, p *entity.Payment, pollUntil time.Time, attemptErr error) error {
	now := utcNow()
	next := now.Add(time.Minute)
	var message any
	if attemptErr != nil {
		message = "第三方处理未完成，请检查集成配置及查询结果"
		next = now.Add(5 * time.Minute)
	}
	if !pollUntil.IsZero() {
		if !pollUntil.After(now) {
			return nil
		}
		if next.After(pollUntil) {
			next = pollUntil
		}
	}
	data := do.Payment{AttemptCount: gdb.Raw("attempt_count + 1"), NextActionAt: &next, LastError: message}
	// A failed lookup cannot renew the creation lease of an unacknowledged attempt.
	if p.PrepayReference != "" || p.Status != string(domain.Created) {
		data.LastAttemptAt = &now
	}
	if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id, Version: p.Version, AttemptCount: p.AttemptCount}).WhereIn("status", livePaymentStates).Data(data).Update(); err != nil {
		return domain.Database(err)
	}
	return nil
}

// refundPaymentMatches accepts callback gateway correlation or a query's verified merchant payment number, never an absent association.
func refundPaymentMatches(result integration.RefundResult, p *entity.Payment) bool {
	if result.JSAPI != (Channel(p.Channel) == integration.ChannelJSAPI) || (result.PaymentNumber == "" && result.PaymentID == "") {
		return false
	}
	return (result.PaymentNumber == "" || result.PaymentNumber == p.PaymentNo) && (result.PaymentID == "" || result.PaymentID == p.ProviderTradeNo)
}

// externalRefund contains only the authenticated correlation facts required for platform reconciliation.
type externalRefund struct {
	PaymentNo       string `json:"paymentNo"`
	ProviderPayment string `json:"providerPaymentId"`
	RefundNo        string `json:"refundNo"`
	ProviderRefund  string `json:"providerRefundId"`
	State           string `json:"state"`
	AmountFen       int64  `json:"amountFen"`
}

// observeExternalRefund records each verified state once, including partial external refunds.
// Neither a number prefix nor receipt of this notification authorizes a commercial transition.
func (s *serviceImpl) observeExternalRefund(ctx context.Context, result integration.RefundResult) error {
	if result.Number == "" || result.PaymentID == "" || result.RefundID == "" || result.AmountFen <= 0 {
		return domain.NotFound()
	}
	var state string
	switch domain.Status(result.State) {
	case domain.Created:
		state = "已创建"
	case domain.Processing:
		state = "处理中"
	case domain.Success:
		state = "成功"
	case domain.Failed:
		state = "失败"
	default:
		return domain.Invalid()
	}
	var p *entity.Payment
	if err := dao.Payment.Ctx(ctx).Fields("order_id,payment_no,provider_trade_no,amount_fen,channel").Where(do.Payment{ProviderTradeNo: result.PaymentID, Status: domain.Success}).Scan(&p); err != nil {
		return domain.Database(err)
	}
	if p == nil || !refundPaymentMatches(result, p) || result.AmountFen > p.AmountFen {
		return domain.NotFound()
	}
	facts := externalRefund{
		PaymentNo: p.PaymentNo, ProviderPayment: p.ProviderTradeNo,
		RefundNo: result.Number, ProviderRefund: result.RefundID,
		State: result.State, AmountFen: result.AmountFen,
	}
	payload, err := json.Marshal(facts)
	if err != nil {
		return domain.Database(err)
	}
	// The verified receipt is immutable. Serialize observations with the commercial
	// order so concurrent callbacks cannot duplicate records or regress its status.
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var order *entity.Order
		if err := dao.Order.Ctx(ctx).Fields("id,status").Where(do.Order{Id: p.OrderId}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if order == nil {
			return domain.NotFound()
		}
		fingerprint := sha256.Sum256([]byte(result.RefundID + "\x00" + result.State))
		key := domain.ExternalRefundEventPrefix + hex.EncodeToString(fingerprint[:])
		var existing *entity.OrderEvent
		if err := dao.OrderEvent.Ctx(ctx).Fields("detail").Where(do.OrderEvent{OrderId: p.OrderId, EventKey: key}).Scan(&existing); err != nil {
			return domain.Database(err)
		}
		if existing != nil {
			var previous externalRefund
			if err := json.Unmarshal([]byte(existing.Detail), &previous); err != nil {
				return domain.Database(err)
			}
			if previous != facts {
				return domain.Conflict()
			}
			return nil
		}
		note := fmt.Sprintf("三润后台代退%s，金额 ¥%d.%02d，请人工核对。\n退款商户单号 %s\n三润退款号 %s\n原支付商户单号 %s\n三润支付号 %s",
			state, facts.AmountFen/100, facts.AmountFen%100, facts.RefundNo, facts.ProviderRefund, facts.PaymentNo, facts.ProviderPayment)
		if _, err := dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{
			OrderId: p.OrderId, EventKey: key, EventType: domain.EventRefundAttention,
			FromStatus: order.Status, ToStatus: order.Status, ActorType: domain.ActorSystem,
			Note: note, Detail: string(payload),
		}).Insert(); err != nil {
			return domain.Database(err)
		}
		return nil
	})
}
