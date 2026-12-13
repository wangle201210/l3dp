// This file verifies gateway idempotency, terminal creation, late receipts and full-refund recovery using rollback-only PostgreSQL records.
// The remote fixture supplies already-verified protocol facts; protocol HMAC and wire parsing have separate owner tests.

package integrationtest

import (
	"context"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// gatewayRemote preserves original gateway numbers and controls each verified operation outcome independently.
type gatewayRemote struct {
	readyGateway
	state          domain.Status
	payments       map[string]integration.PaymentResult
	creates        []integration.PaymentRequest
	queryErr       error
	closeErr       error
	payOnClose     bool
	refund         integration.RefundResult
	refundQueryErr error
	onRefundQuery  func(context.Context, string)
	refundCreates  []integration.RefundRequest
	refundQueries  []string
	sandbox        bool
}

func (r *gatewayRemote) CreatePayment(_ context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
	r.creates = append(r.creates, in)
	if r.payments == nil {
		r.payments = make(map[string]integration.PaymentResult)
	}
	result, exists := r.payments[in.Number]
	if !exists {
		state := r.state
		if state == "" {
			state = domain.Waiting
		}
		result = integration.PaymentResult{Number: in.Number, State: string(state), AmountFen: in.AmountFen, TransactionID: "gateway-" + in.Number}
		result.Sandbox = r.sandbox
		if state == domain.Success {
			result.PaidAt = time.Now().UTC()
		}
		r.payments[in.Number] = result
	}
	out := integration.PaymentCreated{PrepayID: result.TransactionID, Result: &result, Sandbox: r.sandbox}
	if in.Channel == integration.ChannelWXNative {
		out.CodeURL = "weixin://wxpay/bizpayurl?pr=fixture"
	} else {
		out.PayURL = "https://openapi.alipay.com/gateway.do?fixture=1"
	}
	return out, nil
}

// TestSandboxSnapshotSurvivesTerminalQueries never labels an independently configured test application's receipt as a real payment.
func TestSandboxSnapshotSurvivesTerminalQueries(t *testing.T) {
	for _, state := range []domain.Status{domain.Waiting, domain.Success} {
		t.Run(string(state), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("sandbox-"+string(state)))
				requireNoError(t, err)
				remote := &gatewayRemote{state: state, sandbox: true}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				created, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				if !created.Sandbox {
					t.Fatalf("creation dropped sandbox snapshot: %+v", created)
				}
				result := remote.payments[created.Number]
				result.Sandbox = false
				remote.payments[created.Number] = result
				read, err := svc.Get(f.ctx, created.Number)
				requireNoError(t, err)
				if !read.Sandbox {
					t.Fatalf("query or terminal projection cleared sandbox fact: %+v", read)
				}
			})
		})
	}
}

func (r *gatewayRemote) QueryPayment(_ context.Context, number string) (integration.PaymentResult, error) {
	if r.queryErr != nil {
		return integration.PaymentResult{}, r.queryErr
	}
	if result, ok := r.payments[number]; ok {
		return result, nil
	}
	return integration.PaymentResult{}, domain.NotFound()
}

func (r *gatewayRemote) ClosePayment(_ context.Context, number string) error {
	result, ok := r.payments[number]
	if !ok {
		return domain.NotFound()
	}
	if r.payOnClose {
		result.State = string(domain.Success)
		result.PaidAt = time.Now().UTC()
	} else if r.closeErr == nil {
		result.State = string(domain.Closed)
	}
	r.payments[number] = result
	return r.closeErr
}

// TestPaymentLookupsPreserveExpirySchedule interleaves customer requests and
// waiting callbacks with both the first close and a failed close's retry.
func TestPaymentLookupsPreserveExpirySchedule(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("expiry-lookups"))
		requireNoError(t, err)
		isolateRecoveryQueues(t, f, order.ID, 0)
		remote := &gatewayRemote{}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		p, err := svc.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		past := time.Now().UTC().Add(-time.Minute)
		due := func() {
			t.Helper()
			_, err := dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{NextActionAt: &past}).Update()
			requireNoError(t, err)
		}
		waiting := func() {
			t.Helper()
			_, err := svc.Get(f.ctx, p.Number)
			requireNoError(t, err)
			requireNoError(t, svc.ApplyPayment(f.ctx, remote.payments[p.Number]))
		}
		soon := time.Now().UTC().Add(30 * time.Second).Truncate(time.Second)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PaymentExpiresAt: &soon}).Update()
		requireNoError(t, err)
		due()
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID, AttemptCount: 1, NextActionAt: &soon}), 1)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
		requireNoError(t, err)
		due()
		waiting()
		remote.closeErr = domain.Unavailable(nil)
		requireCode(t, svc.ProcessExpired(f.ctx, 10), domain.CodeUnavailable)
		remote.closeErr = nil
		waiting()
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID, AttemptCount: 2}).
			WhereGT("next_action_at", time.Now().UTC().Add(4*time.Minute)), 1)
		requireNoError(t, svc.ProcessExpired(f.ctx, 10))
		if f.order(t, order.ID).Status != string(domain.PendingPayment) {
			t.Fatal("a waiting receipt bypassed the failed-close backoff")
		}
		due()
		waiting()
		requireNoError(t, svc.ProcessExpired(f.ctx, 10))
		if f.order(t, order.ID).Status != string(domain.Expired) || remote.payments[p.Number].State != string(domain.Closed) {
			t.Fatal("a waiting receipt postponed the overdue order's verified closure")
		}
	})
}

func (r *gatewayRemote) Refund(_ context.Context, in integration.RefundRequest) (integration.RefundResult, error) {
	r.refundCreates = append(r.refundCreates, in)
	if r.refund.Number == "" {
		r.refund = integration.RefundResult{Number: in.Number, PaymentNumber: in.PaymentNumber, PaymentID: "gateway-" + in.PaymentNumber, State: string(domain.Processing), RefundID: "gateway-" + in.Number, AmountFen: in.AmountFen}
	}
	return r.refund, nil
}

func (r *gatewayRemote) QueryRefund(ctx context.Context, number string) (integration.RefundResult, error) {
	r.refundQueries = append(r.refundQueries, number)
	if r.onRefundQuery != nil {
		r.onRefundQuery(ctx, number)
	}
	if r.refundQueryErr != nil {
		return integration.RefundResult{}, r.refundQueryErr
	}
	if r.refund.Number != number {
		return integration.RefundResult{}, domain.NotFound()
	}
	return r.refund, nil
}

// TestGatewayCreationUsesReturnedState must not turn idempotent success, failed or closed gateway orders into local waiting.
func TestGatewayCreationUsesReturnedState(t *testing.T) {
	for _, state := range []domain.Status{domain.Created, domain.Waiting, domain.Unknown, domain.Success, domain.Failed, domain.Closed} {
		t.Run(string(state), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("gateway-create-"+string(state)))
				requireNoError(t, err)
				remote := &gatewayRemote{state: state}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				p, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				if p.Status != string(state) {
					t.Fatalf("gateway state fabricated waiting: %+v", p)
				}
				actual := f.order(t, o.ID)
				if state == domain.Success {
					if actual.Status != string(domain.PendingReview) || actual.PaidAmountFen != 2700 || p.CodeURL != "" || p.PayURL != "" {
						t.Fatalf("terminal creation did not apply payment: %+v %+v", p, actual)
					}
				} else if actual.Status != string(domain.PendingPayment) || actual.PaidAmountFen != 0 {
					t.Fatalf("non-success creation invented commercial payment: %+v", actual)
				}
				if state == domain.Created || state == domain.Waiting || state == domain.Unknown {
					again, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
					requireNoError(t, err)
					if again.Number != p.Number || len(remote.creates) != 2 || remote.creates[1].Number != p.Number {
						t.Fatal("gateway duplicate creation changed its idempotency key")
					}
				}
			})
		})
	}
}

// TestLateReceiptsPreserveFinancialFacts captures valid money after cancellation or a different accepted attempt, without resurrecting the commercial order.
func TestLateReceiptsPreserveFinancialFacts(t *testing.T) {
	for _, scenario := range []string{"cancelled", "failed-expired", "different-paid-attempt"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("late-"+scenario))
				requireNoError(t, err)
				remote := &gatewayRemote{}
				beforeExpiry := activityOrder(t, f, o.ID).CustomerActivityVersion
				if scenario == "failed-expired" {
					remote.state = domain.Failed
				}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				first, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				if scenario == "failed-expired" {
					past := time.Now().UTC().Add(-time.Minute)
					_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
					requireNoError(t, err)
					isolateRecoveryQueues(t, f, o.ID, 0)
					requireNoError(t, svc.ProcessExpired(f.ctx, 10))
					if f.order(t, o.ID).Status != string(domain.Expired) {
						t.Fatal("terminal failed payment prevented automatic expiry")
					}
					if got := activityOrder(t, f, o.ID).CustomerActivityVersion; got != beforeExpiry {
						t.Fatal("system expiry invented customer activity")
					}
				} else {
					requireNoError(t, svc.Close(f.ctx, o.ID))
				}
				if scenario == "cancelled" {
					requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
				} else if scenario == "different-paid-attempt" {
					remote.state = domain.Success
					second, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelAliWap, ClientIP: "203.0.113.8"})
					requireNoError(t, err)
					if second.Number == first.Number || second.Status != string(domain.Success) {
						t.Fatal("new accepted attempt was not separate")
					}
				}
				before := f.order(t, o.ID)
				beforeActivity := activityOrder(t, f, o.ID).CustomerActivityVersion
				at := time.Now().UTC()
				late := integration.PaymentResult{Number: first.Number, State: string(domain.Success), TransactionID: "gateway-" + first.Number, AmountFen: 2700, PaidAt: at}
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				late.PaidAt = at.Add(time.Hour)
				requireNoError(t, svc.ApplyPayment(f.ctx, late))
				after := f.order(t, o.ID)
				if after.Status != before.Status || after.Version != before.Version || after.PaidAmountFen != before.PaidAmountFen || after.CommissionAmountFen != before.CommissionAmountFen {
					t.Fatalf("late receipt changed fulfilment or commission: before=%+v after=%+v", before, after)
				}
				if got := activityOrder(t, f, o.ID).CustomerActivityVersion; got != beforeActivity+1 {
					t.Fatalf("new late receipt must increment once while replay stays idempotent: got=%d before=%d", got, beforeActivity)
				}
				var stored *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: first.ID}).Scan(&stored))
				if stored.Status != string(domain.Success) || stored.PaidAt == nil || stored.PaidAt.Sub(at).Abs() > time.Microsecond || stored.LastError == "" {
					t.Fatalf("late money was lost or first observed time changed: %+v", stored)
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventKey: "late_paid:" + first.Number}), 1)
				assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}), 0)
			})
		})
	}
}

// TestCloseConflictStillAppliesSuccessfulQuery handles the gateway's 409 response without cancelling a concurrently paid order.
func TestCloseConflictStillAppliesSuccessfulQuery(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("close-conflict-success"))
		requireNoError(t, err)
		remote := &gatewayRemote{closeErr: domain.Conflict(), payOnClose: true}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		_, err = svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		requireCode(t, svc.Close(f.ctx, o.ID), domain.CodeConflict)
		if actual := f.order(t, o.ID); actual.Status != string(domain.PendingReview) || actual.PaidAmountFen != 2700 {
			t.Fatalf("409 close lost concurrent successful payment: %+v", actual)
		}
	})
}

// TestClosedPaymentQueryCapturesLateSuccess queries the original closed number when a successful notification was missed.
func TestClosedPaymentQueryCapturesLateSuccess(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("closed-query-late"))
		requireNoError(t, err)
		remote := &gatewayRemote{}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		p, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		requireNoError(t, svc.Close(f.ctx, o.ID))
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
		before := f.order(t, o.ID)
		late := remote.payments[p.Number]
		late.State = string(domain.Success)
		late.PaidAt = time.Now().UTC()
		remote.payments[p.Number] = late
		read, err := svc.Get(f.ctx, p.Number)
		requireNoError(t, err)
		if read.Status != string(domain.Success) || read.PaidAt == 0 {
			t.Fatalf("closed lookup hid actual late receipt: %+v", read)
		}
		after := f.order(t, o.ID)
		if after.Status != string(domain.Cancelled) || after.Version != before.Version || after.PaidAmountFen != 0 || after.CommissionAmountFen != 0 {
			t.Fatalf("late lookup resurrected cancellation or invented commission: %+v", after)
		}
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventKey: "late_paid:" + p.Number}), 1)
	})
}

// TestLateWinnerRetiresReplacement checks the durable fallback when the old receipt wins before the new credential is paid.
func TestLateWinnerRetiresReplacement(t *testing.T) {
	for _, race := range []bool{false, true} {
		withTransaction(t, func(t *testing.T, f *transactionFixture) {
			o, err := f.orders.Place(f.ctx, f.selection("late-first"))
			requireNoError(t, err)
			remote := &gatewayRemote{}
			svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
			requireNoError(t, err)
			first, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
			requireNoError(t, err)
			requireNoError(t, svc.Close(f.ctx, o.ID))
			second, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelAliWap, ClientIP: "203.0.113.8"})
			requireNoError(t, err)
			isolateRecoveryQueues(t, f, o.ID, 0)
			result := remote.payments[first.Number]
			result.State = string(domain.Success)
			result.PaidAt = time.Now().UTC()
			remote.payments[first.Number] = result
			requireNoError(t, svc.ApplyPayment(f.ctx, result))
			remote.payOnClose = race
			requireNoError(t, svc.ProcessPending(f.ctx, 10))
			var stored *entity.Payment
			requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: second.ID}).Scan(&stored))
			if race {
				if stored.Status != string(domain.Success) || stored.LastError == "" {
					t.Fatalf("lost competing receipt: %+v", stored)
				}
			} else if stored.Status != string(domain.Closed) || remote.payments[second.Number].State != string(domain.Closed) {
				t.Fatal("replacement still payable")
			}
			requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "original"))
			if f.refundRow(t, o.ID).PaymentId != first.ID {
				t.Fatal("wrong accepted payment")
			}
		})
	}
}

// TestSanrunProviderReferenceWidth exercises both 128-byte IDs through acknowledgement,
// receipt, full refund and replay using the same business order and rollback-only storage.
func TestSanrunProviderReferenceWidth(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("provider-id-width"))
		requireNoError(t, err)
		var (
			number   = "P" + f.code
			tradeID  = strings.Repeat("P", 128-len(f.code)) + f.code
			refundID = strings.Repeat("R", 128-len(f.code)) + f.code
			result   = integration.PaymentResult{Number: number, State: string(domain.Waiting), AmountFen: order.TotalAmountFen, TransactionID: tradeID}
		)
		_, err = dao.Payment.Ctx(f.ctx).Data(do.Payment{OrderId: order.ID, PaymentNo: number, AmountFen: order.TotalAmountFen, Channel: integration.ChannelWXNative, Status: domain.Created}).Insert()
		requireNoError(t, err)
		requireNoError(t, f.payments.ApplyPayment(f.ctx, result))
		result.State, result.PaidAt = string(domain.Success), time.Now().UTC()
		requireNoError(t, f.payments.ApplyPayment(f.ctx, result))
		requireNoError(t, f.payments.ApplyPayment(f.ctx, result))
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: number, PrepayReference: tradeID, ProviderTradeNo: tradeID, Status: domain.Success}), 1)

		requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, "refund with full provider reference"))
		refund := integration.RefundResult{Number: f.refundRow(t, order.ID).RefundNo, PaymentID: tradeID, RefundID: refundID, AmountFen: result.AmountFen, State: string(domain.Processing)}
		requireNoError(t, f.payments.ApplyRefund(f.ctx, refund))
		refund.State, refund.RefundedAt = string(domain.Success), time.Now().UTC()
		requireNoError(t, f.payments.ApplyRefund(f.ctx, refund))
		requireNoError(t, f.payments.ApplyRefund(f.ctx, refund))
		stored := f.refundRow(t, order.ID)
		if stored.ProviderRefundNo != refundID || stored.Status != string(domain.Success) || f.order(t, order.ID).Status != string(domain.Refunded) {
			t.Fatal("provider identifiers were truncated or the full refund was not recorded")
		}
	})
}

// TestPaymentReferencePrefixes checks the same amount, gateway ID and full-refund
// boundaries for ordinary and prefixed business numbers.
func TestPaymentReferencePrefixes(t *testing.T) {
	for _, prefix := range []string{"P_", "DEMO_", "L3DP_DEMO_"} {
		t.Run(prefix, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("prefix-"+prefix))
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, o.ID, 0)
				var (
					number  = prefix + "PAY_" + f.code[15:]
					refund  = prefix + "REF_" + f.code[15:]
					tradeID = prefix + "GATEWAY_" + f.code[15:]
					input   = payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
					result  = integration.PaymentResult{Number: number, State: string(domain.Waiting), AmountFen: o.TotalAmountFen, TransactionID: tradeID}
					remote  = &gatewayRemote{payments: map[string]integration.PaymentResult{number: result}}
				)
				_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{OrderNo: prefix + "ORDER_" + f.code[15:]}).Update()
				requireNoError(t, err)
				_, err = dao.Payment.Ctx(f.ctx).Data(do.Payment{OrderId: o.ID, PaymentNo: number, AmountFen: o.TotalAmountFen, Channel: input.Channel, Status: domain.Created}).Insert()
				requireNoError(t, err)
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				created, err := svc.Create(f.ctx, o.ID, input)
				requireNoError(t, err)
				if created.Number != number || created.Status != string(domain.Waiting) || len(remote.creates) != 1 {
					t.Fatalf("payment number was not sent unchanged: %+v", created)
				}
				wrong := result
				wrong.State, wrong.PaidAt = string(domain.Success), time.Now().UTC()
				wrong.AmountFen++
				remote.payments[number] = wrong
				_, err = svc.Get(f.ctx, number)
				requireCode(t, err, domain.CodeConflict)
				wrong.AmountFen, wrong.TransactionID = o.TotalAmountFen, "unrelated"
				remote.payments[number] = wrong
				requireCode(t, svc.Close(f.ctx, o.ID), domain.CodeConflict)
				if f.order(t, o.ID).Status != string(domain.PendingPayment) {
					t.Fatal("accepted mismatched payment facts")
				}
				result.State, result.PaidAt = string(domain.Success), time.Now().UTC()
				remote.payments[number] = result
				past := time.Now().UTC().Add(-time.Minute)
				_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{PaymentNo: number}).Data(do.Payment{NextActionAt: &past}).Update()
				requireNoError(t, err)
				requireNoError(t, svc.ProcessPending(f.ctx, 10))
				requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "full refund"))
				_, err = dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}).Data(do.Refund{RefundNo: refund, NextActionAt: &past}).Update()
				requireNoError(t, err)
				remote.refund = integration.RefundResult{Number: refund, PaymentNumber: number, PaymentID: tradeID, RefundID: prefix + "refund-id", AmountFen: result.AmountFen, State: string(domain.Failed)}
				requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
				row := f.refundRow(t, o.ID)
				if row.Status != string(domain.Failed) || len(remote.refundCreates) != 1 || remote.refundCreates[0].Number != refund || remote.refundCreates[0].PaymentNumber != number {
					t.Fatalf("original refund was not submitted exactly once: %+v", remote.refundCreates)
				}
				remote.refund.State, remote.refund.RefundedAt = string(domain.Success), time.Now().UTC()
				remote.refund.AmountFen--
				requireCode(t, svc.ReconcileRefund(f.ctx, o.ID, row.Version, refund), domain.CodeConflict)
				remote.refund.AmountFen++
				requireNoError(t, svc.ReconcileRefund(f.ctx, o.ID, row.Version, refund))
				if f.order(t, o.ID).Status != string(domain.Refunded) || len(remote.refundQueries) != 2 || len(remote.refundCreates) != 1 {
					t.Fatal("full verified refund did not reconcile under its original number")
				}
			})
		})
	}
}

// TestRefundSelectsAcceptedAttempt uses the commercial acceptance event rather than the incidental order of successful receipt rows.
func TestRefundSelectsAcceptedAttempt(t *testing.T) {
	for _, lateBefore := range []bool{true, false} {
		name := "after-refund-request"
		if lateBefore {
			name = "before-refund-request"
		}
		t.Run(name, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("accepted-refund-"+name))
				requireNoError(t, err)
				remote := &gatewayRemote{}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				old, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				requireNoError(t, svc.Close(f.ctx, o.ID))
				remote.state = domain.Success
				accepted, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelAliWap, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				late := integration.PaymentResult{Number: old.Number, TransactionID: "gateway-" + old.Number, AmountFen: 2700, State: string(domain.Success), PaidAt: time.Now().UTC()}
				if lateBefore {
					requireNoError(t, svc.ApplyPayment(f.ctx, late))
				}
				requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "accepted original refund"))
				if !lateBefore {
					requireNoError(t, svc.ApplyPayment(f.ctx, late))
				}
				r := f.refundRow(t, o.ID)
				if r.PaymentId != accepted.ID || r.PaymentId == old.ID {
					t.Fatalf("refund selected an incidental late receipt: %+v accepted=%+v old=%+v", r, accepted, old)
				}
				wrong := integration.RefundResult{Number: r.RefundNo, PaymentID: "gateway-" + old.Number, State: string(domain.Success), RefundID: "gateway-refund", AmountFen: 2700, RefundedAt: time.Now().UTC()}
				requireCode(t, svc.ApplyRefund(f.ctx, wrong), domain.CodeConflict)
				wrong.PaymentID = "gateway-" + accepted.Number
				requireNoError(t, svc.ApplyRefund(f.ctx, wrong))
				if f.order(t, o.ID).Status != string(domain.Refunded) {
					t.Fatal("accepted full original refund did not complete")
				}
				var oldRow *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: old.ID}).Scan(&oldRow))
				if oldRow.Status != string(domain.Success) || oldRow.LastError == "" {
					t.Fatal("business refund rewrote an unrelated late receipt")
				}
			})
		})
	}
}

// TestGatewayRefundCorrelationAndAssistedWarning separates verified original full refunds from unknown platform-admin refund facts.
func TestGatewayRefundCorrelationAndAssistedWarning(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, p, _ := f.placeAndPay(t, "gateway-refund-correlation")
		before := f.order(t, o.ID)
		assisted := integration.RefundResult{Number: "ADM-fixture", PaymentID: "gateway-" + p.Number, State: string(domain.Success), RefundID: "admin-refund", AmountFen: 100, RefundedAt: time.Now().UTC()}
		requireNoError(t, f.payments.ApplyRefund(f.ctx, assisted))
		requireNoError(t, f.payments.ApplyRefund(f.ctx, assisted))
		assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}), 0)
		if after := f.order(t, o.ID); after.Status != before.Status || after.Version != before.Version || after.CommissionAmountFen != before.CommissionAmountFen {
			t.Fatal("external assisted refund invented commercial or commission changes")
		}
		var stored *entity.Payment
		requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Scan(&stored))
		if stored.LastError != "" {
			t.Fatal("external assisted refund overwrote the original payment diagnostics")
		}
		other := assisted
		other.Number, other.RefundID, other.AmountFen = "external-2", "admin-refund-2", 105
		processing := other
		processing.State, processing.RefundedAt = string(domain.Processing), time.Time{}
		requireNoError(t, f.payments.ApplyRefund(f.ctx, processing))
		requireNoError(t, f.payments.ApplyRefund(f.ctx, other))
		requireNoError(t, f.payments.ApplyRefund(f.ctx, processing))
		other.AmountFen++
		requireCode(t, f.payments.ApplyRefund(f.ctx, other), domain.CodeConflict)
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefundAttention}), 3)
		for _, view := range []ordering.View{ordering.Customer, ordering.Merchant, ordering.Platform} {
			detail, err := f.orders.Get(f.ctx, o.ID, view)
			requireNoError(t, err)
			var notes []string
			for _, event := range detail.Events {
				if event.Type == string(domain.EventRefundAttention) {
					notes = append(notes, event.Note)
				}
			}
			if view != ordering.Platform {
				if len(notes) != 0 {
					t.Fatalf("%s could see external refund observations", view)
				}
				continue
			}
			if len(notes) != 3 || !strings.Contains(notes[0], "external-2") || !strings.Contains(notes[0], "¥1.05") ||
				!strings.Contains(notes[0], "成功") || !strings.Contains(notes[1], "处理中") ||
				!strings.Contains(notes[2], assisted.PaymentID) || !strings.Contains(notes[2], assisted.Number) ||
				!strings.Contains(notes[2], assisted.RefundID) || !strings.Contains(notes[2], "成功") || !strings.Contains(notes[2], "¥1.00") {
				t.Fatalf("missing or conflicting platform reconciliation records: %v", notes)
			}
		}
		assisted.PaymentNumber = "wrong-payment"
		requireCode(t, f.payments.ApplyRefund(f.ctx, assisted), domain.CodeNotFound)
		assisted.PaymentNumber = ""
		assisted.PaymentID = "unknown-gateway-payment"
		requireCode(t, f.payments.ApplyRefund(f.ctx, assisted), domain.CodeNotFound)
		requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "full before review"))
		r := f.refundRow(t, o.ID)
		result := integration.RefundResult{Number: r.RefundNo, PaymentID: "gateway-" + p.Number, State: string(domain.Success), RefundID: "gateway-refund", AmountFen: 2700, RefundedAt: time.Now().UTC()}
		wrong := result
		wrong.PaymentID = "wrong-original-payment"
		requireCode(t, f.payments.ApplyRefund(f.ctx, wrong), domain.CodeConflict)
		requireNoError(t, f.payments.ApplyRefund(f.ctx, result))
		if f.order(t, o.ID).Status != string(domain.Refunded) {
			t.Fatal("gateway-only payment correlation did not finish a valid full refund")
		}
	})
}

// TestGatewayRefundFailureIsNotResubmitted keeps failed refund history and only retries an unknown confirmed-missing original number.
func TestGatewayRefundFailureIsNotResubmitted(t *testing.T) {
	for _, state := range []domain.Status{domain.Failed, domain.Unknown} {
		t.Run(string(state), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, p, _ := f.placeAndPay(t, "refund-recover-"+string(state))
				requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "full before review"))
				r := f.refundRow(t, o.ID)
				past := time.Now().UTC().Add(-time.Minute)
				_, err := dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{Status: state, NextActionAt: &past, LastError: "支付平台确认退款失败，等待平台核对"}).Update()
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, o.ID, 0)
				_, err = dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{NextActionAt: &past}).Update()
				requireNoError(t, err)
				remote := &gatewayRemote{}
				if state == domain.Failed {
					remote.refund = integration.RefundResult{Number: r.RefundNo, PaymentID: "gateway-" + p.Number, State: string(domain.Failed), RefundID: "gateway-refund", AmountFen: 2700}
				} else {
					remote.refundQueryErr = domain.NotFound()
				}
				svc, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
				if state == domain.Failed {
					if len(remote.refundCreates) != 0 || len(remote.refundQueries) != 0 || f.refundRow(t, o.ID).LastError == "" {
						t.Fatal("failed refund was recreated or lost manual warning")
					}
				} else if len(remote.refundCreates) != 1 || remote.refundCreates[0].Number != r.RefundNo || remote.refundCreates[0].PaymentNumber != p.Number || remote.refundCreates[0].AmountFen != 2700 {
					t.Fatalf("missing uncertain refund did not retain the original idempotency scope: %+v", remote.refundCreates)
				}
			})
		})
	}
}

// TestRefundRecoveryHonorsCallback delivers a verified callback while the gateway is
// still returning an older absence response. The stale query must never issue a refund.
func TestRefundRecoveryHonorsCallback(t *testing.T) {
	for _, state := range []domain.Status{domain.Created, domain.Processing, domain.Success, domain.Failed} {
		t.Run(string(state), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, paid, receipt := f.placeAndPay(t, "refund-callback-"+string(state))
				isolateRecoveryQueues(t, f, order.ID, 0)
				requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, "lost response"))
				row := f.refundRow(t, order.ID)
				past := time.Now().UTC().Add(-time.Minute)
				_, err := dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: row.Id}).Data(do.Refund{Status: domain.Unknown, NextActionAt: &past}).Update()
				requireNoError(t, err)
				fact := integration.RefundResult{Number: row.RefundNo, PaymentID: receipt.TransactionID, RefundID: "verified-" + row.RefundNo, AmountFen: paid.AmountFen, State: string(state)}
				if state == domain.Success {
					fact.RefundedAt = time.Now().UTC()
				}
				remote := &gatewayRemote{refundQueryErr: domain.NotFound(), onRefundQuery: func(ctx context.Context, number string) {
					if number != row.RefundNo {
						t.Fatal("queried the wrong original refund")
					}
					requireNoError(t, f.payments.ApplyRefund(ctx, fact))
				}}
				svc, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
				expected := state
				if state == domain.Created {
					expected = domain.Unknown
				}
				current := f.refundRow(t, order.ID)
				if len(remote.refundQueries) != 1 || len(remote.refundCreates) != 0 || current.Status != string(expected) || current.ProviderRefundNo != fact.RefundID {
					t.Fatalf("stale lookup overrode callback or submitted again: queries=%d creates=%d status=%s provider=%q", len(remote.refundQueries), len(remote.refundCreates), current.Status, current.ProviderRefundNo)
				}
				if state == domain.Created {
					// The created state is still locally unknown but the gateway ID
					// proves acceptance even if the next lookup also reports absence.
					remote.onRefundQuery = nil
					_, err = dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: row.Id}).Data(do.Refund{NextActionAt: &past}).Update()
					requireNoError(t, err)
					requireCode(t, svc.ProcessRefunds(f.ctx, 10), domain.CodeNotFound)
					if len(remote.refundQueries) != 2 || len(remote.refundCreates) != 0 {
						t.Fatal("acknowledged refund was reissued after a contradictory lookup")
					}
				}
			})
		})
	}
}

// TestRefundReplayPreservesSchedule proves old observations cannot regress a
// processing refund or postpone its next query, even when the deadline has passed.
func TestRefundReplayPreservesSchedule(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, paid, receipt := f.placeAndPay(t, "refund-replay")
		isolateRecoveryQueues(t, f, order.ID, 0)
		requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, "processing refund"))
		row := f.refundRow(t, order.ID)
		fact := integration.RefundResult{Number: row.RefundNo, PaymentID: receipt.TransactionID, RefundID: "gateway-" + row.RefundNo, AmountFen: paid.AmountFen, State: string(domain.Processing)}
		requireNoError(t, f.payments.ApplyRefund(f.ctx, fact))
		past := time.Now().UTC().Add(-time.Minute)
		_, err := dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: row.Id}).Data(do.Refund{NextActionAt: &past}).Update()
		requireNoError(t, err)
		before := f.refundRow(t, order.ID)
		for _, state := range []domain.Status{domain.Processing, domain.Created, domain.Unknown} {
			fact.State = string(state)
			requireNoError(t, f.payments.ApplyRefund(f.ctx, fact))
			after := f.refundRow(t, order.ID)
			if after.Status != before.Status || after.Version != before.Version || !after.NextActionAt.Equal(*before.NextActionAt) {
				t.Errorf("%s observation regressed or deferred refund: %s version=%d next=%v", state, after.Status, after.Version, after.NextActionAt)
			}
		}
		fact.State, fact.RefundedAt = string(domain.Success), time.Now().UTC()
		remote := &gatewayRemote{refund: fact}
		svc, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
		if len(remote.refundQueries) != 1 || len(remote.refundCreates) != 0 || f.order(t, order.ID).Status != string(domain.Refunded) {
			t.Fatal("due refund was not resolved by a single query")
		}
	})
}

// TestAcknowledgedPaymentRecoveryQueriesOnly keeps verified gateway references
// during contradictory absence responses and accepts a subsequent valid receipt.
func TestAcknowledgedPaymentRecoveryQueriesOnly(t *testing.T) {
	for _, state := range []domain.Status{domain.Created, domain.Unknown} {
		t.Run(string(state), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, err := f.orders.Place(f.ctx, f.selection("acknowledged-"+string(state)))
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, order.ID, 0)
				remote := &gatewayRemote{state: state}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				p, err := svc.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				fact := remote.payments[p.Number]
				past := time.Now().UTC().Add(-time.Minute)
				due := func() {
					t.Helper()
					_, err := dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{NextActionAt: &past}).Update()
					requireNoError(t, err)
				}
				due()
				remote.queryErr = domain.NotFound()
				err = svc.ProcessPending(f.ctx, 10)
				if len(remote.creates) != 1 || err == nil {
					t.Fatalf("lookup absence caused another submission or was ignored: creates=%d err=%v", len(remote.creates), err)
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID, PrepayReference: fact.TransactionID, Status: state, AttemptCount: 1}).WhereGT("next_action_at", time.Now().UTC()), 1)
				remote.queryErr = nil
				fact.State, fact.PaidAt = string(domain.Success), time.Now().UTC()
				remote.payments[p.Number] = fact
				due()
				requireNoError(t, svc.ProcessPending(f.ctx, 10))
				if len(remote.creates) != 1 || f.order(t, order.ID).Status != string(domain.PendingReview) {
					t.Fatal("original payment was not recovered through query alone")
				}
			})
		})
	}
}

// TestMissingGatewayPaymentRecoversSameNumber covers a crash between the local reservation and provider dispatch without a user identity.
func TestMissingGatewayPaymentRecoversSameNumber(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("missing-provider-create"))
		requireNoError(t, err)
		p, err := f.payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		past := time.Now().UTC().Add(-time.Minute)
		isolateRecoveryQueues(t, f, o.ID, 0)
		_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{Status: domain.Unknown, PrepayReference: "", NextActionAt: &past, Version: gdb.Raw("version + 1")}).Update()
		requireNoError(t, err)
		remote := &gatewayRemote{}
		actor := &systemOnlyAccess{}
		svc, err := payservice.New(actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		if len(remote.creates) != 1 || remote.creates[0].Number != p.Number || remote.creates[0].AmountFen != 2700 || remote.creates[0].ClientIP != "" || actor.calls != 0 {
			t.Fatalf("recovery invented identity, IP, amount or number: %+v", remote.creates)
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}), 1)
	})
}
