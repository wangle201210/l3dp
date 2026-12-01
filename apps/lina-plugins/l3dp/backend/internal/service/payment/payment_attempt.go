// This file claims a single owned payment attempt, invokes JSAPI and reconciles authenticated results.

package payment

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// payer checks the owner plugin's enabled state and reads the current user's verified app-scoped identity.
func (s *serviceImpl) payer(ctx context.Context) (string, error) {
	if s.config.AppID == "" {
		return "", domain.Unavailable(nil)
	}
	enabled, err := s.plugins.State().IsProviderEnabled(ctx, plugincap.PluginID("linapro-extlogin-core"))
	if err != nil {
		return "", err
	}
	if !enabled {
		return "", domain.Unavailable(nil)
	}
	u, err := s.access.User(ctx)
	if err != nil {
		return "", err
	}
	id, err := strconv.Atoi(u)
	if err != nil {
		return "", domain.Denied()
	}
	links, err := s.identities.Linkage().ListByUser(ctx, id)
	if err != nil {
		return "", err
	}
	prefix := s.config.AppID + ":"
	for _, l := range links {
		if l.Provider == Provider && strings.HasPrefix(l.Subject, prefix) {
			value := strings.TrimPrefix(l.Subject, prefix)
			if value != "" {
				return value, nil
			}
		}
	}
	return "", domain.Unavailable(nil)
}

// project preserves integer fen and never exposes raw callbacks, keys or payer identity.
func project(r *entity.Payment) Payment {
	return Payment{Channel: Channel(r.Channel), ID: r.Id, Number: r.PaymentNo, OrderID: r.OrderId, Status: r.Status, AmountFen: r.AmountFen, PaidAt: domain.Milli(r.PaidAt)}
}

// Create persists the recovery source before issuing external I/O, and reuses the exact live merchant number.
func (s *serviceImpl) Create(ctx context.Context, id int64, in CreateInput) (Payment, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Payment{}, err
	}
	if in.Channel != integration.ChannelJSAPI && in.Channel != integration.ChannelH5 {
		return Payment{}, domain.Invalid()
	}
	var openid string
	if in.Channel == integration.ChannelJSAPI {
		openid, err = s.payer(ctx)
		if err != nil {
			return Payment{}, err
		}
	} else if _, err = netip.ParseAddr(in.ClientIP); err != nil {
		return Payment{}, domain.Invalid()
	}
	var row *entity.Payment
	err = dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var o *entity.Order
		if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id, CustomerId: cid}).LockUpdate().Scan(&o); err != nil {
			return domain.Database(err)
		}
		if o == nil {
			return domain.NotFound()
		}
		if o.Status != string(domain.PendingPayment) {
			return domain.Conflict()
		}
		if o.PaymentExpiresAt != nil && !o.PaymentExpiresAt.After(utcNow()) {
			return domain.Conflict()
		}
		if err := dao.Payment.Ctx(ctx).Where(do.Payment{OrderId: id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success}).Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row != nil {
			if Channel(row.Channel) != in.Channel {
				return domain.Conflict()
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
		pid, err := dao.Payment.Ctx(ctx).Data(do.Payment{Channel: in.Channel, OrderId: id, PaymentNo: number, AmountFen: o.TotalAmountFen, Status: domain.Created}).InsertAndGetId()
		if err != nil {
			return domain.Database(err)
		}
		row = &entity.Payment{Channel: string(in.Channel), Id: pid, OrderId: id, PaymentNo: number, AmountFen: o.TotalAmountFen, Status: string(domain.Created)}
		return nil
	})
	if err != nil {
		return Payment{}, err
	}
	created, err := s.remote.CreatePayment(ctx, integration.PaymentRequest{Channel: Channel(row.Channel), ClientIP: in.ClientIP, Number: row.PaymentNo, OpenID: openid, AmountFen: row.AmountFen, Description: "3D打印订单"})
	if err != nil {
		if _, dbErr := dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown}).Data(do.Payment{Status: domain.Unknown, LastError: "远程支付结果待查询", NextActionAt: timePointer(utcNow().Add(time.Minute))}).Update(); dbErr != nil {
			return Payment{}, domain.Database(dbErr)
		}
		return Payment{}, err
	}
	if _, err = dao.Payment.Ctx(ctx).Where(do.Payment{Id: row.Id}).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown}).Data(do.Payment{Status: domain.Waiting, PrepayReference: created.PrepayID}).Update(); err != nil {
		return Payment{}, domain.Database(err)
	}
	out := project(row)
	out.Status = string(domain.Waiting)
	out.Parameters = created.Parameters
	out.H5URL = created.H5URL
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
	if row.Status != string(domain.Success) && row.Status != string(domain.Closed) {
		result, err := s.remote.QueryPayment(ctx, number)
		if err != nil {
			return Payment{}, err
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

// ApplyPayment locks the commercial order before its attempt to match all review/refund lock ordering.
func (s *serviceImpl) ApplyPayment(ctx context.Context, result integration.PaymentResult) error {
	var found *entity.Payment
	if err := dao.Payment.Ctx(ctx).Where(do.Payment{PaymentNo: result.Number}).Scan(&found); err != nil {
		return domain.Database(err)
	}
	if found == nil {
		return domain.NotFound()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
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
		if p.Status == string(domain.Success) {
			if result.State == string(domain.Success) && (p.ProviderTradeNo != result.TransactionID || p.AmountFen != result.AmountFen) {
				return domain.Conflict()
			}
			return nil
		}
		switch domain.Status(result.State) {
		case domain.Success:
			if result.AmountFen != p.AmountFen || result.AmountFen != o.TotalAmountFen || result.TransactionID == "" || o.Status != string(domain.PendingPayment) {
				return domain.Conflict()
			}
			at := result.PaidAt
			if at.IsZero() {
				return domain.Invalid()
			}
			at = at.UTC()
			commission, err := domain.Commission(o.GoodsAmountFen-o.DiscountAmountFen, o.CommissionRateBps)
			if err != nil {
				return err
			}
			if _, err = dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Success, ProviderTradeNo: result.TransactionID, PaidAt: &at, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			if _, err = dao.Order.Ctx(ctx).Where(do.Order{Id: o.Id, Version: o.Version}).Data(do.Order{Status: domain.PendingReview, PaidAt: &at, PaidAmountFen: p.AmountFen, PaidGoodsAmountFen: o.GoodsAmountFen - o.DiscountAmountFen, CommissionAmountFen: commission, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			_, err = dao.OrderEvent.Ctx(ctx).Data(do.OrderEvent{OrderId: o.Id, EventKey: "paid:" + p.PaymentNo, EventType: domain.EventPaid, FromStatus: o.Status, ToStatus: domain.PendingReview, ActorType: domain.ActorSystem}).Insert()
			if err != nil {
				return domain.Database(err)
			}
			return nil
		case domain.Closed:
			now := utcNow()
			if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Closed, ClosedAt: &now, Version: gdb.Raw("version + 1")}).Update(); err != nil {
				return domain.Database(err)
			}
			return nil
		case domain.Waiting, domain.Unknown, domain.Failed:
			if p.Status == string(domain.Closed) {
				return nil
			}
			state := domain.Status(result.State)
			if state == domain.Failed {
				// PAYERROR is not proof of merchant-order closure. Keep the original active key until a verified CLOSED result.
				state = domain.Unknown
			}
			if _, err := dao.Payment.Ctx(ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: state, NextActionAt: timePointer(utcNow().Add(time.Minute))}).Update(); err != nil {
				return domain.Database(err)
			}
			return nil
		default:
			return domain.Conflict()
		}
	})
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
	if p.Status == string(domain.Success) {
		return false, nil
	}
	if p.Status == string(domain.Closed) {
		return true, nil
	}
	result, err := s.remote.QueryPayment(ctx, p.PaymentNo)
	if err != nil {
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
	if result.State != string(domain.Closed) {
		if err = s.remote.ClosePayment(ctx, p.PaymentNo); err != nil {
			return false, err
		}
		result, err = s.remote.QueryPayment(ctx, p.PaymentNo)
		if err != nil {
			return false, err
		}
		if result.Number != p.PaymentNo {
			return false, domain.Conflict()
		}
		if err = s.ApplyPayment(ctx, result); err != nil {
			return false, err
		}
	}
	return result.State == string(domain.Closed), nil
}
