// This file claims a single owned payment attempt, invokes Sanrun and reconciles authenticated results.

package payment

import (
	"context"
	"encoding/json"
	"errors"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/logger"
	"net/netip"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// project preserves integer fen and never exposes raw callbacks, keys or payer identity.
func project(r *entity.Payment) Payment {
	return Payment{Channel: Channel(r.Channel), ID: r.Id, Number: r.PaymentNo, OrderID: r.OrderId, Status: r.Status, Sandbox: r.IsSandbox, AmountFen: r.AmountFen, PaidAt: domain.Milli(r.PaidAt)}
}

// gateway binds every operation to the immutable local payment channel.
func (s *serviceImpl) gateway(channel Channel) integration.Service {
	if channel == integration.ChannelJSAPI {
		return s.remote.JSAPI()
	}
	return s.remote
}

// JSAPIAppID exposes only a deployment-owned public identifier.
func (s *serviceImpl) JSAPIAppID(_ context.Context) string { return s.remote.JSAPI().JSAPIAppID() }

// Create reuses the live merchant number and replaces a credential-less attempt only after verified closure.
func (s *serviceImpl) Create(ctx context.Context, id int64, in CreateInput) (Payment, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Payment{}, err
	}
	if in.Channel != integration.ChannelWXNative && in.Channel != integration.ChannelAliWap && in.Channel != integration.ChannelJSAPI {
		return Payment{}, domain.Invalid()
	}
	if _, err = netip.ParseAddr(in.ClientIP); err != nil {
		return Payment{}, domain.Invalid()
	}
	// Authorize before token acquisition, outside the transaction. The claim rechecks
	// ownership, deadline and status under lock after any wait for the app token.
	if _, err := ownedPayableOrder(ctx, cid, id, false); err != nil {
		return Payment{}, err
	}
	gateway := s.gateway(in.Channel)
	var openID string
	if in.Channel == integration.ChannelJSAPI {
		if gateway.JSAPIAppID() == "" {
			return Payment{}, domain.Unavailable(nil)
		}
		if in.WechatCode == "" {
			return Payment{}, domain.Invalid()
		}
		identity, err := gateway.WechatOAuthIdentity(ctx, in.WechatCode)
		if err != nil {
			return Payment{}, err
		}
		if identity.OpenID == "" {
			return Payment{}, domain.Unavailable(nil)
		}
		openID = identity.OpenID
	}
	for attempt := range 2 {
		request, err := gateway.PreparePayment(ctx)
		if err != nil {
			return Payment{}, err
		}
		request.ClientIP, request.OpenID = in.ClientIP, openID
		row, err := s.claimAttempt(ctx, cid, id, in.Channel)
		if err != nil {
			return Payment{}, err
		}
		out, err := s.createAttempt(ctx, row, request)
		if err != nil {
			return Payment{}, err
		}
		if out.Status != string(domain.Waiting) || out.Sandbox || out.CodeURL != "" || out.PayURL != "" || out.JSAPI != nil {
			return out, nil
		}
		// One request can replace at most one old attempt. A concurrent caller
		// may already have opened the replacement; never close it in a loop.
		if attempt == 1 {
			return Payment{}, domain.Unavailable(nil)
		}
		closed, err := s.closeAttempt(ctx, row)
		if err != nil {
			return Payment{}, err
		}
		if !closed {
			return s.Get(ctx, row.PaymentNo)
		}
	}
	return Payment{}, domain.Unavailable(nil)
}

// ownedPayableOrder uses the same commercial checks for the preflight and the locked reservation.
func ownedPayableOrder(ctx context.Context, cid, id int64, lock bool) (*entity.Order, error) {
	q := dao.Order.Ctx(ctx).Fields("id,status,created_at,painting_quoted_at,payment_expires_at,total_amount_fen").Where(do.Order{Id: id, CustomerId: cid})
	if lock {
		q = q.LockUpdate()
	}
	var o *entity.Order
	if err := q.Scan(&o); err != nil {
		return nil, domain.Database(err)
	}
	if o == nil {
		return nil, domain.NotFound()
	}
	if o.Status != string(domain.PendingPayment) || !domain.PaymentDeadline(o.CreatedAt, o.PaintingQuotedAt, o.PaymentExpiresAt).After(utcNow()) {
		return nil, domain.Conflict()
	}
	return o, nil
}

// claimAttempt checks the current customer's commercial order under its lock before reusing or inserting an attempt.
func (s *serviceImpl) claimAttempt(ctx context.Context, cid, id int64, channel Channel) (*entity.Payment, error) {
	var row *entity.Payment
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		o, err := ownedPayableOrder(ctx, cid, id, true)
		if err != nil {
			return err
		}
		if err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row != nil {
			if Channel(row.Channel) != channel {
				return bizerr.NewCode(domain.CodePaymentChannelConflict, bizerr.P("channel", row.Channel), bizerr.P("paymentNo", row.PaymentNo))
			}
			return nil
		}
		var lines []*entity.OrderItem
		if err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{OrderId: id}).Scan(&lines); err != nil {
			return domain.Database(err)
		}
		if len(lines) == 0 {
			return domain.Conflict()
		}
		models := make([]int64, 0, len(lines))
		for _, l := range lines {
			models = append(models, l.ModelId)
		}
		n, err := dao.Model.Ctx(ctx).WhereIn("id", models).WhereNotNull("archive_storage_path").WhereNotNull("archived_at").Count()
		if err != nil {
			return domain.Database(err)
		}
		unique := make(map[int64]struct{}, len(models))
		for _, v := range models {
			unique[v] = struct{}{}
		}
		if n != len(unique) {
			return domain.Conflict()
		}
		number, err := domain.Number("P")
		if err != nil {
			return err
		}
		pid, err := dao.Payment.Ctx(ctx).Data(do.Payment{Channel: channel, OrderId: id, PaymentNo: number, AmountFen: o.TotalAmountFen, Status: domain.Created}).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		row = &entity.Payment{Channel: string(channel), Id: pid, OrderId: id, PaymentNo: number, AmountFen: o.TotalAmountFen, Status: string(domain.Created)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}

// creatingPayment protects an unacknowledged remote create, including when a late receipt
// moves the next scan forward. A lost worker cannot hold the payment indefinitely.
func creatingPayment(p *entity.Payment) bool {
	return p.Status == string(domain.Created) && p.PrepayReference == "" &&
		p.LastAttemptAt != nil && time.Since(*p.LastAttemptAt) < time.Minute
}

// payableOrder rechecks the deadline on both sides of the gateway call, including legacy orders.
func payableOrder(ctx context.Context, id int64, now time.Time) *gdb.Model {
	return dao.Order.Ctx(ctx).Fields("id").Where(do.Order{Id: id, Status: domain.PendingPayment}).
		Where("COALESCE(painting_quoted_at, created_at) > ?", now.Add(-domain.PaymentWindow)).
		Where("(payment_expires_at IS NULL OR payment_expires_at > ?)", now)
}

// reserveCreate serializes the first submission and missing-order recovery. Version and
// order status reject a stale lookup that raced with another submission or a receipt.
func reserveCreate(ctx context.Context, p *entity.Payment) error {
	if creatingPayment(p) {
		return domain.Conflict()
	}
	if p.PrepayReference != "" {
		// A repeated credential request uses an already acknowledged number.
		return nil
	}
	now := utcNow()
	payable := payableOrder(ctx, p.OrderId, now)
	res, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id, Version: p.Version, Status: p.Status, PrepayReference: ""}).
		WhereIn("order_id", payable).WhereIn("status", livePaymentStates).Data(do.Payment{
		Status: domain.Created, LastAttemptAt: &now, NextActionAt: timePointer(now.Add(time.Minute)), Version: gdb.Raw("version + 1"),
	}).Update()
	if err != nil {
		return domain.Database(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		return domain.Conflict()
	}
	p.Version++
	return nil
}

// createAttempt is shared by customer initiation and confirmed-missing recovery; it never invents a user context or merchant number.
func (s *serviceImpl) createAttempt(ctx context.Context, row *entity.Payment, request integration.PaymentRequest) (Payment, error) {
	createCtx, cancel := context.WithTimeout(ctx, recoveryBudget)
	defer cancel()
	if err := reserveCreate(createCtx, row); err != nil {
		return Payment{}, err
	}
	request.Channel, request.Number = Channel(row.Channel), row.PaymentNo
	request.AmountFen, request.Description = row.AmountFen, "3D打印订单"
	created, err := s.gateway(request.Channel).CreatePayment(createCtx, request)
	if err != nil {
		if _, dbErr := dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id, Version: row.Version}).WhereIn("status", livePaymentStates).Data(do.Payment{Status: domain.Unknown, LastError: "远程支付结果待查询", NextActionAt: timePointer(utcNow().Add(time.Minute)), Version: gdb.Raw("version + 1")}).Update(); dbErr != nil {
			return Payment{}, domain.Database(dbErr)
		}
		return Payment{}, err
	}
	if created.Result == nil || created.Result.Number != row.PaymentNo || created.Result.AmountFen != row.AmountFen || created.PrepayID == "" || created.Result.TransactionID != created.PrepayID {
		return Payment{}, domain.Conflict()
	}
	result := *created.Result
	result.Sandbox = result.Sandbox || created.Sandbox
	if err = s.ApplyPayment(ctx, result); err != nil {
		return Payment{}, err
	}
	if err = dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id}).Scan(&row); err != nil {
		return Payment{}, domain.Database(err)
	}
	out := project(row)
	if row.Status == string(domain.Created) || row.Status == string(domain.Waiting) || row.Status == string(domain.Unknown) {
		// A different number may have won while the gateway was creating this credential.
		payable, err := payableOrder(ctx, row.OrderId, utcNow()).Exist()
		if err != nil {
			return Payment{}, domain.Database(err)
		}
		if !payable {
			// Persist a due close even if the earlier wake-up ran during creation or the pool is full.
			if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id}).WhereIn("status", livePaymentStates).
				Data(do.Payment{NextActionAt: timePointer(utcNow())}).Update(); err != nil {
				return Payment{}, domain.Database(err)
			}
			s.enqueue(ctx, row.OrderId, s.closeOutstanding)
			return Payment{}, domain.Conflict()
		}
		out.CodeURL, out.PayURL, out.JSAPI = created.CodeURL, created.PayURL, created.JSAPI
	}
	return out, nil
}

// timePointer creates business timestamps without touching GoFrame automatic audit fields.
func timePointer(t time.Time) *time.Time { return &t }

// Get verifies customer ownership before calling the remote query API.
func (s *serviceImpl) Get(ctx context.Context, number string) (Payment, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Payment{}, err
	}
	var row *entity.Payment
	if err = dao.Payment.Ctx(ctx).Where(do.Payment{PaymentNo: number}).WhereIn("order_id", dao.Order.Ctx(ctx).Fields("id").Where(do.Order{CustomerId: cid})).Scan(&row); err != nil {
		return Payment{}, domain.Database(err)
	}
	if row == nil {
		return Payment{}, domain.NotFound()
	}
	if row.Status != string(domain.Success) {
		result, err := s.gateway(Channel(row.Channel)).QueryPayment(ctx, number)
		if err != nil {
			return Payment{}, err
		}
		if result.Number != row.PaymentNo {
			return Payment{}, domain.Conflict()
		}
		if err = s.ApplyPayment(ctx, result); err != nil {
			return Payment{}, err
		}
		if err = dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id}).Scan(&row); err != nil {
			return Payment{}, domain.Database(err)
		}
	}
	return project(row), nil
}

// acknowledge binds the first verified gateway ID, including a query after a lost
// create response. The caller holds the commercial order and payment locks.
func acknowledge(ctx context.Context, p *entity.Payment, result integration.PaymentResult) error {
	var ack do.Payment
	if result.Sandbox && !p.IsSandbox {
		ack.IsSandbox = true
	}
	if result.TransactionID != "" {
		if (p.PrepayReference != "" && p.PrepayReference != result.TransactionID) ||
			(p.ProviderTradeNo != "" && p.ProviderTradeNo != result.TransactionID) {
			return domain.Conflict()
		}
		if p.PrepayReference == "" {
			ack.PrepayReference = result.TransactionID
		}
	}
	if ack.PrepayReference == nil && ack.IsSandbox == nil {
		return nil
	}
	if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(ack).Update(); err != nil {
		return domain.Database(err)
	}
	return nil
}

// ApplyPayment locks the commercial order before its attempt to match all review/refund lock ordering.
func (s *serviceImpl) ApplyPayment(ctx context.Context, result integration.PaymentResult) error {
	var found *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{PaymentNo: result.Number}).Scan(&found); err != nil {
		return domain.Database(err)
	}
	if found == nil {
		return domain.NotFound()
	}
	var closeOther bool
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var o *entity.Order
		var p *entity.Payment
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: found.OrderId}).LockUpdate().Scan(&o); err != nil {
			return domain.Database(err)
		}
		if err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: found.Id}).LockUpdate().Scan(&p); err != nil {
			return domain.Database(err)
		}
		if o == nil || p == nil {
			return domain.NotFound()
		}
		if result.JSAPI != (Channel(p.Channel) == integration.ChannelJSAPI) || result.AmountFen != p.AmountFen || p.AmountFen != o.TotalAmountFen {
			return domain.Conflict()
		}
		if err := acknowledge(ctx, p, result); err != nil {
			return err
		}
		if p.Status == string(domain.Success) {
			if result.State == string(domain.Success) && p.ProviderTradeNo != result.TransactionID {
				return domain.Conflict()
			}
			return nil
		}
		switch domain.Status(result.State) {
		case domain.Success:
			if err := applyReceipt(ctx, o, p, result); err != nil {
				return err
			}
			// Only a previously terminal number can have a live successor. Persist its
			// wake-up atomically with acceptance so a crash cannot lose the close.
			if p.Status == string(domain.Closed) || p.Status == string(domain.Failed) {
				result, err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: o.Id}).WhereIn("status", livePaymentStates).
					Data(do.Payment{NextActionAt: timePointer(utcNow())}).Update()
				if err != nil {
					return domain.Database(err)
				}
				count, err := result.RowsAffected()
				if err != nil {
					return domain.Database(err)
				}
				closeOther = count != 0
			}
			return s.activity.Record(ctx, o.Id)
		case domain.Closed:
			now := utcNow()
			if p.Status == string(domain.Closed) {
				return nil
			}
			if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Closed, ClosedAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			return nil
		case domain.Created, domain.Waiting, domain.Unknown, domain.Failed:
			if p.Status == string(domain.Closed) || p.Status == string(domain.Failed) {
				return nil
			}
			message := ""
			if result.State == string(domain.Failed) {
				message = "支付平台已确认失败，重新付款将创建新的商户单号"
			}
			// A waiting query or callback is an observation, not a new scan. Only
			// reservation and recovery own the next poll, close or retry time.
			if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Status(result.State), LastError: message}).Update(); err != nil {
				return domain.Database(err)
			}
			return nil
		default:
			return domain.Conflict()
		}
	})
	if err == nil && closeOther {
		s.enqueue(ctx, found.OrderId, s.closeOutstanding)
	}
	return err
}

// applyReceipt runs under the caller's order-then-attempt locks, preserving every verified receipt while accepting commercial payment at most once.
func applyReceipt(ctx context.Context, o *entity.Order, p *entity.Payment, result integration.PaymentResult) error {
	if result.TransactionID == "" || result.PaidAt.IsZero() {
		return domain.Invalid()
	}
	at := result.PaidAt.UTC()
	accepted := o.Status == string(domain.PendingPayment) && o.PaidAmountFen == 0 && o.PaidAt == nil
	note := ""
	if !accepted {
		note = "已核实迟到或重复收款，订单不自动恢复，请平台人工核对原交易"
	}
	if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Success, ProviderTradeNo: result.TransactionID, PaidAt: &at, LastError: note, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	if !accepted {
		detail, err := json.Marshal(struct {
			PaymentNo         string `json:"paymentNo"`
			ProviderPaymentID string `json:"providerPaymentId"`
			AmountFen         int64  `json:"amountFen"`
			ManualReview      bool   `json:"manualReview"`
		}{p.PaymentNo, result.TransactionID, p.AmountFen, true})
		if err != nil {
			return domain.Database(err)
		}
		if _, err = dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: o.Id, EventKey: "late_paid:" + p.PaymentNo, EventType: domain.EventPaid, FromStatus: o.Status, ToStatus: o.Status, ActorType: domain.ActorSystem, Note: note, Detail: string(detail)}).Insert(); err != nil {
			return domain.Database(err)
		}
		logger.Warningf(ctx, "l3dp late or duplicate receipt needs reconciliation payment=%s order=%d", p.PaymentNo, o.Id)
		return nil
	}
	commission, err := domain.Commission(o.GoodsAmountFen-o.DiscountAmountFen, o.CommissionRateBps)
	if err != nil {
		return err
	}
	if _, err = dao.Order.Ctx(ctx).Where(do.Order{Id: o.Id, Version: o.Version}).Data(do.Order{Status: domain.PendingReview, PaidAt: &at, PaidAmountFen: p.AmountFen, PaidGoodsAmountFen: o.GoodsAmountFen - o.DiscountAmountFen, CommissionAmountFen: commission, Version: gdb.Raw("version + 1")}).Update(); err != nil {
		return domain.Database(err)
	}
	if _, err = dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: o.Id, EventKey: "paid:" + p.PaymentNo, EventType: domain.EventPaid, FromStatus: o.Status, ToStatus: domain.PendingReview, ActorType: domain.ActorSystem}).Insert(); err != nil {
		return domain.Database(err)
	}
	return nil
}

// Close verifies ownership and queries before and after a close, preserving any concurrently successful payment.
func (s *serviceImpl) Close(ctx context.Context, id int64) error {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return err
	}
	var p *entity.Payment
	if err = dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("order_id", dao.Order.Ctx(ctx).Fields("id").Where(do.Order{CustomerId: cid})).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).Scan(&p); err != nil {
		return domain.Database(err)
	}
	if p == nil {
		return nil
	}
	if p.Status == string(domain.Success) {
		return domain.Conflict()
	}
	closed, err := s.closeAttempt(ctx, p)
	if err != nil {
		return err
	}
	if !closed {
		return domain.Conflict()
	}
	return nil
}

// closeAttempt is shared by an authorized customer close and the system expiry worker; it never derives a customer identity.
// A late successful query is applied before returning false, so callers cannot cancel a paid commercial order.
func (s *serviceImpl) closeAttempt(ctx context.Context, p *entity.Payment) (bool, error) {
	if p.Status == string(domain.Success) || creatingPayment(p) {
		return false, nil
	}
	if p.Status == string(domain.Closed) {
		return true, nil
	}
	result, err := s.gateway(Channel(p.Channel)).QueryPayment(ctx, p.PaymentNo)
	if err != nil {
		if bizerr.Is(err, domain.CodeNotFound) {
			return closeMissingAttempt(ctx, p)
		}
		return false, err
	}
	if result.Number != p.PaymentNo {
		return false, domain.Conflict()
	}
	if err = s.ApplyPayment(ctx, result); err != nil {
		return false, err
	}
	if result.State == string(domain.Success) {
		return false, nil
	}
	if result.State == string(domain.Failed) {
		return true, nil
	}
	if result.State != string(domain.Closed) {
		closeErr := s.gateway(Channel(p.Channel)).ClosePayment(ctx, p.PaymentNo)
		result, err = s.gateway(Channel(p.Channel)).QueryPayment(ctx, p.PaymentNo)
		if err != nil {
			return false, errors.Join(closeErr, err)
		}
		if result.Number != p.PaymentNo {
			return false, domain.Conflict()
		}
		if err = s.ApplyPayment(ctx, result); err != nil {
			return false, err
		}
		if result.State == string(domain.Success) {
			return false, nil
		}
		if closeErr != nil && result.State != string(domain.Closed) && result.State != string(domain.Failed) {
			return false, closeErr
		}
	}
	return result.State == string(domain.Closed) || result.State == string(domain.Failed), nil
}

// closeMissingAttempt retires only a never-acknowledged attempt after an authenticated absence fact.
// Recheck under order-then-payment locks so a concurrent receipt cannot be lost; late receipts remain auditable.
func closeMissingAttempt(ctx context.Context, expected *entity.Payment) (bool, error) {
	closed := false
	err := dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var (
			order *entity.Order
			row   *entity.Payment
		)
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: expected.OrderId}).LockUpdate().Scan(&order); err != nil {
			return domain.Database(err)
		}
		if err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: expected.Id, OrderId: expected.OrderId, PaymentNo: expected.PaymentNo}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if order == nil || row == nil {
			return domain.NotFound()
		}
		if row.Status == string(domain.Success) {
			return nil
		}
		if row.Status == string(domain.Closed) || row.Status == string(domain.Failed) {
			closed = true
			return nil
		}
		if row.Version != expected.Version || creatingPayment(row) {
			return nil
		}
		if (row.Status != string(domain.Created) && row.Status != string(domain.Unknown)) || row.PrepayReference != "" || row.ProviderTradeNo != "" {
			return domain.Unavailable(nil)
		}
		now := utcNow()
		if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id, Version: row.Version}).Data(do.Payment{Status: domain.Closed, ClosedAt: &now, LastError: "", Version: gdb.Raw("version + 1")}).Update(); err != nil {
			return domain.Database(err)
		}
		closed = true
		return nil
	})
	return closed, err
}
