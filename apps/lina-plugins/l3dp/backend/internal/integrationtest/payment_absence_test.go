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
	readyGateway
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

// TestLateRoutinePollPreservesCloseBackoff lets an expiry worker finish while
// the previous poll is still waiting for the gateway. Only one schedule can win.
func TestLateRoutinePollPreservesCloseBackoff(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("poll-crossing-expiry"))
		requireNoError(t, err)
		isolateRecoveryQueues(t, f, order.ID, 0)
		p, err := f.payments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		past := time.Now().UTC().Add(-time.Minute)
		_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{NextActionAt: &past}).Update()
		requireNoError(t, err)
		expiry, err := payservice.New(&systemOnlyAccess{}, &recoveryProvider{queryErr: domain.Unavailable(nil)}, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		var scheduled *entity.Payment
		remote := &absentCreateRemote{onQuery: func(ctx context.Context, number string) error {
			// Advance the commercial deadline inside the rollback fixture instead of sleeping.
			_, err := dao.Order.Ctx(ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
			requireNoError(t, err)
			requireCode(t, expiry.ProcessExpired(ctx, 10), domain.CodeUnavailable)
			requireNoError(t, dao.Payment.Ctx(ctx).Where(do.Payment{PaymentNo: number}).Scan(&scheduled))
			return domain.Unavailable(nil)
		}}
		worker, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		requireCode(t, worker.ProcessPending(f.ctx, 10), domain.CodeUnavailable)
		if scheduled == nil || scheduled.NextActionAt == nil || scheduled.AttemptCount != 1 {
			t.Fatal("expiry failed to schedule its own retry while a regular poll was in flight")
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID, AttemptCount: 1, NextActionAt: scheduled.NextActionAt}), 1)
	})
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
				expected := domain.Expired
				if scenario == "customer" {
					expected = domain.Cancelled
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
						requireCode(t, svc.ProcessExpired(f.ctx, 10), domain.CodeUnavailable)
						requireNoError(t, svc.ProcessExpired(f.ctx, 10))
						requireNoError(t, svc.ProcessPending(f.ctx, 10))
						if remote.queries != 1 || f.order(t, o.ID).Status != string(domain.PendingPayment) {
							t.Fatal("another scan ignored the expiry backoff or guessed the payment outcome")
						}
						_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Data(do.Payment{NextActionAt: &past}).Update()
						requireNoError(t, err)
					}
					requireNoError(t, svc.ProcessExpired(f.ctx, 10))
				}
				var closed *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.Id}).Scan(&closed))
				if closed.Status != string(domain.Closed) || closed.ClosedAt == nil || f.order(t, o.ID).Status != string(expected) || remote.creates != 1 || remote.closes != 0 {
					t.Fatalf("absence created an unnecessary remote order or failed cancellation: %+v creates=%d closes=%d", closed, remote.creates, remote.closes)
				}
				late := integration.PaymentResult{Number: p.PaymentNo, State: string(domain.Success), TransactionID: "late-" + p.PaymentNo, AmountFen: p.AmountFen, PaidAt: time.Now().UTC()}
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				order := f.order(t, o.ID)
				if order.Status != string(expected) || order.PaidAmountFen != 0 || order.CommissionAmountFen != 0 {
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

// TestFirstPaymentLookupAfterLostCreate proves a verified lookup binds the gateway ID
// without renewing the local create lease or attributing a different receipt to this order.
func TestFirstPaymentLookupAfterLostCreate(t *testing.T) {
	for _, scenario := range []string{"scheduled", "customer", "lost-worker", "failed-query"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("first-lookup-"+scenario))
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, o.ID, 0)
				remote := &gatewayRemote{state: domain.Created}
				lost := &absentCreateRemote{onCreate: func(ctx context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
					_, err := remote.CreatePayment(ctx, in)
					requireNoError(t, err)
					return integration.PaymentCreated{}, domain.Unavailable(nil)
				}}
				svc, err := payservice.New(f.actor, lost, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
				_, err = svc.Create(f.ctx, o.ID, input)
				requireCode(t, err, domain.CodeUnavailable)
				number := remote.creates[0].Number
				verified := remote.payments[number]
				past := time.Now().UTC().Add(-2 * time.Minute)
				data := do.Payment{NextActionAt: &past}
				if scenario == "lost-worker" || scenario == "failed-query" {
					data.Status, data.LastAttemptAt = domain.Created, &past
				}
				_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}).Data(data).Update()
				requireNoError(t, err)
				svc, err = payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				switch scenario {
				case "customer":
					_, err = svc.Get(f.ctx, number)
					requireNoError(t, err)
				case "failed-query":
					remote.queryErr = domain.Unavailable(nil)
					requireCode(t, svc.ProcessPending(f.ctx, 10), domain.CodeUnavailable)
					remote.queryErr = nil
					requireNoError(t, svc.Close(f.ctx, o.ID))
					return
				default:
					requireNoError(t, svc.ProcessPending(f.ctx, 10))
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{
					PaymentNo: number, Status: domain.Created, PrepayReference: verified.TransactionID,
				}), 1)
				wrong := verified
				wrong.TransactionID, wrong.State, wrong.PaidAt = "unrelated", string(domain.Success), time.Now().UTC()
				requireCode(t, svc.ApplyPayment(f.ctx, wrong), domain.CodeConflict)
				if f.order(t, o.ID).Status != string(domain.PendingPayment) {
					t.Fatal("lookup or mismatched receipt advanced the order")
				}
				retry, err := svc.Create(f.ctx, o.ID, input)
				requireNoError(t, err)
				if retry.Number != number || len(remote.creates) != 2 {
					t.Fatal("customer retry did not reuse the acknowledged payment")
				}
				requireNoError(t, svc.Close(f.ctx, o.ID))
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: number, Status: domain.Closed}), 1)
			})
		})
	}
}

// creatingPaymentRemote interleaves a competing operation before the gateway sees the new number.
type creatingPaymentRemote struct {
	gatewayRemote
	beforeCreate func(context.Context, integration.PaymentRequest)
}

func (r *creatingPaymentRemote) CreatePayment(ctx context.Context, input integration.PaymentRequest) (integration.PaymentCreated, error) {
	if r.beforeCreate != nil {
		r.beforeCreate(ctx, input)
	}
	return r.gatewayRemote.CreatePayment(ctx, input)
}

// TestLateReceiptDuringReplacement covers a missing lookup racing with an actual in-flight create.
func TestLateReceiptDuringReplacement(t *testing.T) {
	for _, scenario := range []string{"close", "close-timeout", "lost-worker"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("payment-in-flight"))
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, o.ID, 0)
				remote := &creatingPaymentRemote{}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
				first, err := svc.Create(f.ctx, o.ID, input)
				requireNoError(t, err)
				requireNoError(t, svc.Close(f.ctx, o.ID))
				var replacement string
				remote.beforeCreate = func(ctx context.Context, in integration.PaymentRequest) {
					replacement = in.Number
					late := remote.payments[first.Number]
					late.State = string(domain.Success)
					late.PaidAt = time.Now().UTC()
					remote.payments[first.Number] = late
					requireNoError(t, svc.ApplyPayment(ctx, late))
					requireNoError(t, svc.ProcessPending(ctx, 50))
					assertRows(t, dao.Payment.Ctx(ctx).Where(do.Payment{PaymentNo: replacement, Status: domain.Closed}), 0)
				}
				input.Channel = integration.ChannelAliWap
				second, err := svc.Create(f.ctx, o.ID, input)
				requireCode(t, err, domain.CodeConflict)
				if second.CodeURL != "" || second.PayURL != "" || replacement == "" || replacement == first.Number {
					t.Fatalf("unexpected replacement credential or number: %+v", second)
				}
				if scenario == "lost-worker" {
					// Recreate the committed state if the original process died before recording the remote response.
					past := time.Now().UTC().Add(-2 * time.Minute)
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: replacement}).Data(do.Payment{
						Status: domain.Created, LastAttemptAt: &past, NextActionAt: &past, PrepayReference: "",
					}).Update()
					requireNoError(t, err)
					svc, err = payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
					requireNoError(t, err)
				}
				if scenario == "close-timeout" {
					remote.closeErr = domain.Unavailable(context.DeadlineExceeded)
					requireCode(t, svc.ProcessPending(f.ctx, 50), domain.CodeUnavailable)
					assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: replacement, Status: domain.Waiting}), 1)
					remote.closeErr = nil
					past := time.Now().UTC().Add(-time.Minute)
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: replacement}).Data(do.Payment{NextActionAt: &past}).Update()
					requireNoError(t, err)
				}
				requireNoError(t, svc.ProcessPending(f.ctx, 50))
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: replacement, Status: domain.Closed}), 1)
				if remote.payments[replacement].State != string(domain.Closed) || len(remote.creates) != 2 || f.order(t, o.ID).Status != string(domain.PendingReview) {
					t.Fatal("replacement remained payable, was recreated or changed the accepted order")
				}
			})
		})
	}
}

// TestCancelDuringPaymentCreate refuses premature local closure and preserves a later receipt after verified cancellation.
func TestCancelDuringPaymentCreate(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("create-returning-after-cancel"))
		requireNoError(t, err)
		remote := &creatingPaymentRemote{}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
		remote.beforeCreate = func(ctx context.Context, _ integration.PaymentRequest) {
			remote.beforeCreate = nil
			requireCode(t, svc.Close(ctx, o.ID), domain.CodeConflict)
			requireCode(t, f.orders.CancelUnpaid(ctx, o.ID, ordering.Customer), domain.CodeConflict)
			_, err := svc.Create(ctx, o.ID, input)
			requireCode(t, err, domain.CodeConflict)
		}
		out, err := svc.Create(f.ctx, o.ID, input)
		requireNoError(t, err)
		if out.Status != string(domain.Waiting) || len(remote.creates) != 1 {
			t.Fatalf("concurrent request retired or duplicated a pending payment: %+v", out)
		}
		requireNoError(t, svc.Close(f.ctx, o.ID))
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
		if remote.payments[out.Number].State != string(domain.Closed) {
			t.Fatal("customer cancellation left the remote order active")
		}
		requireNoError(t, svc.ApplyPayment(f.ctx, integration.PaymentResult{Number: out.Number, State: string(domain.Success), AmountFen: out.AmountFen, TransactionID: "gateway-" + out.Number, PaidAt: time.Now().UTC()}))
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

// missingJSAPI supplies payment-only OAuth but deliberately loses the first create.
type missingJSAPI struct{ absentCreateRemote }

func (r *missingJSAPI) JSAPI() integration.Service { return r }
func (*missingJSAPI) JSAPIAppID() string           { return "wx-fixture" }
func (*missingJSAPI) WechatOAuthIdentity(context.Context, string) (integration.Identity, error) {
	return integration.Identity{OpenID: "test-payer"}, nil
}

// TestMissingJSAPINeverReplaysOAuth verifies a worker can retire a missing number without obtaining a payer.
func TestMissingJSAPINeverReplaysOAuth(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("jsapi-absent"))
		requireNoError(t, err)
		isolateRecoveryQueues(t, f, o.ID, 0)
		remote := &missingJSAPI{}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		_, err = svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelJSAPI, ClientIP: "203.0.113.8", WechatCode: "test-code"})
		requireCode(t, err, domain.CodeUnavailable)
		past := time.Now().UTC().Add(-2 * time.Minute)
		_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}).Data(do.Payment{NextActionAt: &past, LastAttemptAt: &past}).Update()
		requireNoError(t, err)
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID, Status: domain.Closed}), 1)
		if remote.creates != 1 || remote.queries != 1 || remote.closes != 0 || f.order(t, o.ID).Status != string(domain.PendingPayment) {
			t.Fatal("absent JSAPI payment was resubmitted or the commercial order was changed")
		}
	})
}
