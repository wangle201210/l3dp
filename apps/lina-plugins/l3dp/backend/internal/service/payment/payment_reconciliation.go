// This file reconciles a confirmed-failed full refund with verified provider facts without creating another refund request.

package payment

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// PlatformRefund reads an existing business refund after platform order authorization, without contacting a provider.
func (s *serviceImpl) PlatformRefund(ctx context.Context, orderID int64) (Refund, error) {
	if _, err := s.access.Operator(ctx, "l3dp:orders:read"); err != nil {
		return Refund{}, err
	}
	var row *entity.Refund
	if err := dao.Refund.Ctx(ctx).Where(do.Refund{OrderId: orderID}).Scan(&row); err != nil {
		return Refund{}, domain.Database(err)
	}
	if row == nil {
		return Refund{}, domain.NotFound()
	}
	return Refund{OrderID: row.OrderId, Number: row.RefundNo, Status: row.Status, AmountFen: row.AmountFen, Reason: row.Reason, Error: row.LastError, ResolutionNumber: row.ResolutionRefundNo, Version: row.Version}, nil
}

// ReconcileRefund queries only; an operator's input is never a success fact or permission to issue another full refund.
func (s *serviceImpl) ReconcileRefund(ctx context.Context, orderID int64, version int, number string) error {
	user, err := s.access.Operator(ctx, "l3dp:finance:pay")
	if err != nil {
		return err
	}
	if _, err := s.access.Operator(ctx, "l3dp:orders:read"); err != nil {
		return err
	}
	number = strings.TrimSpace(number)
	if orderID <= 0 || version < 0 || len(number) > 64 || number == "" {
		return domain.Invalid()
	}
	var original *entity.Refund
	if err := dao.Refund.Ctx(ctx).Where(do.Refund{OrderId: orderID}).Scan(&original); err != nil {
		return domain.Database(err)
	}
	if original == nil {
		return domain.NotFound()
	}
	if original.Status == string(domain.Success) && (original.ResolutionRefundNo == number || (original.ResolutionRefundNo == "" && original.RefundNo == number)) {
		return nil
	}
	if original.Status != string(domain.Failed) || original.Version != version {
		return domain.Conflict()
	}
	var originalPayment *entity.Payment
	if err := dao.Payment.Ctx(ctx).Fields("channel").Where(do.Payment{Id: original.PaymentId, OrderId: orderID}).Scan(&originalPayment); err != nil {
		return domain.Database(err)
	}
	if originalPayment == nil {
		return domain.Conflict()
	}
	result, err := s.gateway(Channel(originalPayment.Channel)).QueryRefund(ctx, number)
	if err != nil {
		return err
	}
	if result.Number != number || result.State != string(domain.Success) || result.PaymentID == "" || result.RefundID == "" || result.RefundedAt.IsZero() {
		return domain.Conflict()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		return reconcileVerifiedRefund(ctx, original, version, result, user)
	})
}

// reconcileVerifiedRefund rechecks current business facts under the same lock order as original refund callbacks.
func reconcileVerifiedRefund(ctx context.Context, original *entity.Refund, version int, result integration.RefundResult, user string) error {
	var (
		order *entity.Order
		row   *entity.Refund
		paid  *entity.Payment
	)
	if err := dao.Order.Ctx(ctx).Where(do.Order{Id: original.OrderId}).LockUpdate().Scan(&order); err != nil {
		return domain.Database(err)
	}
	if err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: original.Id, OrderId: original.OrderId}).LockUpdate().Scan(&row); err != nil {
		return domain.Database(err)
	}
	if order == nil || row == nil {
		return domain.NotFound()
	}
	if row.Status == string(domain.Success) && (row.ResolutionRefundNo == result.Number || (row.ResolutionRefundNo == "" && row.RefundNo == result.Number)) {
		return nil
	}
	if row.Status != string(domain.Failed) || row.Version != version || order.Status != string(domain.Refunding) || order.ReviewStatus == string(domain.ReviewApproved) {
		return domain.Conflict()
	}
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.PaymentId, OrderId: original.OrderId, Status: domain.Success}).Scan(&paid); err != nil {
		return domain.Database(err)
	}
	if paid == nil || paid.ProviderTradeNo == "" || result.PaymentID != paid.ProviderTradeNo || !refundPaymentMatches(result, paid) || result.AmountFen != row.AmountFen || row.AmountFen != paid.AmountFen || paid.AmountFen != order.PaidAmountFen {
		return domain.Conflict()
	}
	// A different gateway ID is valid only for a separately verified assisted refund.
	if result.Number == row.RefundNo && row.ProviderRefundNo != "" && result.RefundID != row.ProviderRefundNo {
		return domain.Conflict()
	}
	used, err := dao.Refund.Ctx(ctx).WhereNot("id", row.Id).Where("refund_no = ? OR resolution_refund_no = ?", result.Number, result.Number).Exist()
	if err != nil {
		return domain.Database(err)
	}
	if used {
		return domain.Conflict()
	}
	// Preserve the original failed request even when upgrading a legacy failed row without a business event.
	failure := integration.RefundResult{Number: row.RefundNo, State: string(domain.Failed), RefundID: row.ProviderRefundNo, AmountFen: row.AmountFen}
	if err := refundEvent(ctx, order, row, domain.EventRefundFailed, "refund-failed:"+row.RefundNo, "支付平台确认原退款失败，转平台人工核对", "", failure); err != nil {
		return err
	}
	return finishRefund(ctx, order, row, result, result.Number, user)
}

// finishRefund is called only with the commercial order and refund locked and verified original-payment full-amount facts.
func finishRefund(ctx context.Context, order *entity.Order, row *entity.Refund, result integration.RefundResult, resolution, user string) error {
	if result.RefundedAt.IsZero() || result.RefundID == "" {
		return domain.Invalid()
	}
	at := result.RefundedAt.UTC()
	data := do.Refund{Status: domain.Success, ProviderRefundNo: result.RefundID, RefundedAt: &at, LastError: "", Version: gdb.Raw("version + 1")}
	if resolution != "" {
		data.ResolutionRefundNo = resolution
	}
	if _, err := dao.Refund.Ctx(ctx).Where(do.Refund{Id: row.Id}).Data(data).Update(); err != nil {
		return domain.Database(err)
	}
	if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: order.Id, Version: order.Version}).Data(do.Order{Status: domain.Refunded, RefundedAt: &at, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	if err := refundEvent(ctx, order, row, domain.EventRefunded, "refunded:"+row.RefundNo, "", "", result); err != nil {
		return err
	}
	if resolution != "" {
		return refundEvent(ctx, order, row, domain.EventRefundReconciled, "refund-reconciled:"+row.RefundNo, "已通过支付平台核实人工处理的原单全额退款", user, result)
	}
	return nil
}

// refundEvent preserves original and resolution request identities without storing provider responses, secrets or customer contact details.
func refundEvent(ctx context.Context, order *entity.Order, row *entity.Refund, kind domain.EventType, key, note, user string, result integration.RefundResult) error {
	payload, err := json.Marshal(struct {
		Original string `json:"originalRefundNo"`
		Observed string `json:"observedRefundNo"`
		Provider string `json:"providerRefundNo"`
		State    string `json:"state"`
		Amount   int64  `json:"amountFen"`
	}{row.RefundNo, result.Number, result.RefundID, result.State, result.AmountFen})
	if err != nil {
		return domain.Database(err)
	}
	actor := domain.ActorSystem
	if user != "" {
		actor = domain.ActorOperator
	}
	to := order.Status
	if kind == domain.EventRefunded || kind == domain.EventRefundReconciled {
		to = string(domain.Refunded)
	}
	data := do.OrderEvent{OrderId: order.Id, EventKey: key, EventType: kind, FromStatus: order.Status, ToStatus: to, ActorType: actor, Note: note, Detail: string(payload)}
	if user != "" {
		data.OperatorId = user
	}
	if _, err := dao.OrderEvent.Ctx(ctx).Data(data).OnConflict(dao.OrderEvent.Columns().OrderId, dao.OrderEvent.Columns().EventKey).InsertIgnore(); err != nil {
		return domain.Database(err)
	}
	return nil
}
