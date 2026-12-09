// This file verifies cancellation and expiry after an unacknowledged create, using only scoped absence facts.
// Every fixture rolls back; late successful payments remain cash facts without reopening cancelled orders.

package integrationtest

import (
	"context"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// absentCreateRemote models a create timeout before any provider acknowledgement, followed by scoped lookup absence.
type absentCreateRemote struct {
	integration.Service
	creates  int
	closes   int
	queries  int
	onQuery  func(context.Context, string) error
	onCreate func(context.Context, integration.PaymentRequest) (integration.PaymentCreated, error)
}

func (r *absentCreateRemote) CreatePayment(ctx context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
	r.creates++
	if r.onCreate != nil {
		return r.onCreate(ctx, in)
	}
	return integration.PaymentCreated{}, domain.Unavailable(nil)
}

func (r *absentCreateRemote) QueryPayment(ctx context.Context, number string) (integration.PaymentResult, error) {
	r.queries++
	if r.onQuery != nil {
		if err := r.onQuery(ctx, number); err != nil {
			return integration.PaymentResult{}, err
		}
	}
	return integration.PaymentResult{}, domain.NotFound()
}

func (r *absentCreateRemote) ClosePayment(context.Context, string) error {
	r.closes++
	return domain.NotFound()
}

// TestMissingPaymentCanCancelWithoutRemoteCreate covers a timeout followed by customer cancellation or system expiry.
func TestMissingPaymentCanCancelWithoutRemoteCreate(t *testing.T) {
	for _, scenario := range []string{"customer", "expired", "expiry-query-transient"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("absent-"+scenario))
				requireNoError(t, err)
				remote := &absentCreateRemote{}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				_, err = svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireCode(t, err, domain.CodeUnavailable)
				var p *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}).Scan(&p))
				if p == nil || p.Status != string(domain.Unknown) || p.PrepayReference != "" {
					t.Fatalf("timeout did not preserve an unacknowledged original attempt: %+v", p)
				}
				if scenario == "customer" {
					requireNoError(t, svc.Close(f.ctx, o.ID))
					requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
				} else {
					past := time.Now().UTC().Add(-time.Minute)
					isolateRecoveryQueues(t, f, o.ID, 0)
					_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
					requireNoError(t, err)
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{NextActionAt: &past}).Update()
					requireNoError(t, err)
					if scenario == "expiry-query-transient" {
						remote.onQuery = func(context.Context, string) error {
							if remote.queries == 1 {
								return domain.Unavailable(nil)
							}
							return nil
						}
						requireCode(t, svc.ProcessPending(f.ctx, 10), domain.CodeUnavailable)
					}
					requireNoError(t, svc.ProcessPending(f.ctx, 10))
				}
				var closed *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Scan(&closed))
				if closed.Status != string(domain.Closed) || closed.ClosedAt == nil || f.order(t, o.ID).Status != string(domain.Cancelled) || remote.creates != 1 || remote.closes != 0 {
					t.Fatalf("absence created an unnecessary remote order or failed cancellation: %+v creates=%d closes=%d", closed, remote.creates, remote.closes)
				}
				late := integration.PaymentResult{Number: p.PaymentNo, State: string(domain.Success), TransactionID: "late-" + p.PaymentNo, AmountFen: p.AmountFen, PaidAt: time.Now().UTC()}
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				order := f.order(t, o.ID)
				if order.Status != string(domain.Cancelled) || order.PaidAmountFen != 0 || order.CommissionAmountFen != 0 {
					t.Fatalf("late receipt reopened or commissioned cancelled order: %+v", order)
				}
				var paid *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Scan(&paid))
				if paid.Status != string(domain.Success) || paid.LastError == "" {
					t.Fatalf("late receipt was lost or has no reconciliation warning: %+v", paid)
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventKey: "late_paid:" + p.PaymentNo}), 1)
				assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}), 0)
			})
		})
	}
}

// TestMissingPaymentClosePreservesUncertainty rejects lookup outages and never retires acknowledged provider payments.
func TestMissingPaymentClosePreservesUncertainty(t *testing.T) {
	for _, scenario := range []string{"network-error", "waiting", "acknowledged-unknown", "receipt-race"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("absent-"+scenario))
				requireNoError(t, err)
				remote := &absentCreateRemote{}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				_, err = svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireCode(t, err, domain.CodeUnavailable)
				var p *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}).Scan(&p))
				switch scenario {
				case "network-error":
					remote.onQuery = func(context.Context, string) error { return domain.Unavailable(nil) }
				case "waiting":
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{Status: domain.Waiting}).Update()
					requireNoError(t, err)
				case "acknowledged-unknown":
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{PrepayReference: "existing-provider-reference"}).Update()
					requireNoError(t, err)
				case "receipt-race":
					remote.onQuery = func(ctx context.Context, number string) error {
						return svc.ApplyPayment(ctx, integration.PaymentResult{Number: number, State: string(domain.Success), TransactionID: "paid-" + number, AmountFen: p.AmountFen, PaidAt: time.Now().UTC()})
					}
				}
				err = svc.Close(f.ctx, o.ID)
				if scenario == "receipt-race" {
					requireCode(t, err, domain.CodeConflict)
					if order := f.order(t, o.ID); order.Status != string(domain.PendingReview) || order.PaidAmountFen != p.AmountFen {
						t.Fatalf("absence overwrote concurrent receipt: %+v", order)
					}
				} else {
					requireCode(t, err, domain.CodeUnavailable)
					requireCode(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer), domain.CodeConflict)
				}
				var current *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Scan(&current))
				if current.ClosedAt != nil || current.Status == string(domain.Closed) || remote.creates != 1 || remote.closes != 0 {
					t.Fatalf("uncertain acknowledged attempt was closed: %+v", current)
				}
			})
		})
	}
}

// TestPaymentCreateReturningAfterCancellation exposes no launch credentials and retains a later successful receipt for reconciliation.
func TestPaymentCreateReturningAfterCancellation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("create-returning-after-cancel"))
		requireNoError(t, err)
		remote := &absentCreateRemote{}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		// The local claim already exists when external creation starts. Simulate the other
		// request cancelling after scoped absence, before this provider response arrives.
		remote.onCreate = func(ctx context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
			if err := svc.Close(ctx, o.ID); err != nil {
				return integration.PaymentCreated{}, err
			}
			if err := f.orders.CancelUnpaid(ctx, o.ID, ordering.Customer); err != nil {
				return integration.PaymentCreated{}, err
			}
			result := integration.PaymentResult{Number: in.Number, State: string(domain.Waiting), AmountFen: in.AmountFen, TransactionID: "late-create-" + in.Number}
			return integration.PaymentCreated{PrepayID: result.TransactionID, Result: &result, CodeURL: "weixin://wxpay/bizpayurl?pr=late"}, nil
		}
		out, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if out.Status != string(domain.Closed) || out.CodeURL != "" || out.PayURL != "" || remote.creates != 1 {
			t.Fatalf("late create reopened attempt or exposed launch credentials: %+v", out)
		}
		requireNoError(t, svc.ApplyPayment(f.ctx, integration.PaymentResult{Number: out.Number, State: string(domain.Success), AmountFen: out.AmountFen, TransactionID: "late-create-" + out.Number, PaidAt: time.Now().UTC()}))
		if order := f.order(t, o.ID); order.Status != string(domain.Cancelled) || order.PaidAmountFen != 0 || order.CommissionAmountFen != 0 {
			t.Fatalf("late paid cancelled order was accepted commercially: %+v", order)
		}
		var row *entity.Payment
		requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: out.ID}).Scan(&row))
		if row.Status != string(domain.Success) || row.LastError == "" {
			t.Fatalf("late successful create lost reconciliation facts: %+v", row)
		}
	})
}
