// This file reproduces Sanrun's credential-free idempotent replies against rollback-only PostgreSQL orders.
// Recovery must confirm closure before creating one replacement attempt and must preserve concurrent payment facts.

package integrationtest

import (
	"context"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// reopenPaymentRemote only returns launch credentials on an original create, matching Sanrun's live idempotency contract.
// Failure controls apply to recovery lookups/closure after each test has created its first unpaid attempt.
type reopenPaymentRemote struct {
	*gatewayRemote
	queries            []string
	closes             []string
	payOnQuery         bool
	unknownAfterClose  bool
	queryAfterCloseErr bool
	missingFreshLaunch bool
}

// CreatePayment keeps all original financial facts while withholding credentials from an already-existing gateway order.
func (r *reopenPaymentRemote) CreatePayment(ctx context.Context, in integration.PaymentRequest) (integration.PaymentCreated, error) {
	_, exists := r.payments[in.Number]
	out, err := r.gatewayRemote.CreatePayment(ctx, in)
	if exists || r.missingFreshLaunch {
		out.CodeURL, out.PayURL = "", ""
	}
	return out, err
}

// QueryPayment models verified receipts and an unavailable follow-up lookup without inventing a successful close.
func (r *reopenPaymentRemote) QueryPayment(ctx context.Context, number string) (integration.PaymentResult, error) {
	r.queries = append(r.queries, number)
	if r.queryAfterCloseErr && len(r.closes) != 0 {
		return integration.PaymentResult{}, domain.Unavailable(nil)
	}
	if r.payOnQuery {
		result := r.payments[number]
		result.State, result.PaidAt = string(domain.Success), time.Now().UTC()
		r.payments[number] = result
	}
	return r.gatewayRemote.QueryPayment(ctx, number)
}

// ClosePayment records the exact original number and can leave the provider's status unresolved after a close response.
func (r *reopenPaymentRemote) ClosePayment(ctx context.Context, number string) error {
	r.closes = append(r.closes, number)
	err := r.gatewayRemote.ClosePayment(ctx, number)
	if r.unknownAfterClose {
		result := r.payments[number]
		result.State = string(domain.Unknown)
		r.payments[number] = result
	}
	return err
}

// TestPaymentReopenRepeatedlyRestoresCredentials exercises close/reopen and refresh-equivalent repeated creates for both channels.
func TestPaymentReopenRepeatedlyRestoresCredentials(t *testing.T) {
	for _, channel := range []integration.PaymentChannel{integration.ChannelWXNative, integration.ChannelAliWap} {
		t.Run(string(channel), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, err := f.orders.Place(f.ctx, f.selection("reopen-"+string(channel)))
				requireNoError(t, err)
				remote := &reopenPaymentRemote{gatewayRemote: &gatewayRemote{}}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: channel, ClientIP: "203.0.113.8"}
				previous, err := svc.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				for attempt := range 3 {
					next, err := svc.Create(f.ctx, order.ID, input)
					requireNoError(t, err)
					if next.Number == previous.Number || next.Status != string(domain.Waiting) || next.AmountFen != 2700 || next.Channel != channel {
						t.Fatalf("reopen %d did not return a distinct payable attempt: before=%+v after=%+v", attempt, previous, next)
					}
					if channel == integration.ChannelWXNative && next.CodeURL == "" || channel == integration.ChannelAliWap && next.PayURL == "" {
						t.Fatalf("reopen %d still lacks launch credentials: %+v", attempt, next)
					}
					var closed *entity.Payment
					requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: previous.ID}).Scan(&closed))
					if closed == nil || closed.Status != string(domain.Closed) || closed.PaymentNo != previous.Number || closed.ClosedAt == nil {
						t.Fatalf("old attempt was not durably confirmed closed: %+v", closed)
					}
					previous = next
				}
				if len(remote.creates) != 7 || len(remote.closes) != 3 || len(remote.queries) != 6 {
					t.Fatalf("unexpected recovery I/O creates=%d closes=%d queries=%d", len(remote.creates), len(remote.closes), len(remote.queries))
				}
				for _, request := range remote.creates {
					if request.AmountFen != 2700 || request.Channel != channel || request.ClientIP != input.ClientIP {
						t.Fatalf("recovery changed customer-confirmed payment terms: %+v", request)
					}
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 4)
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID, Status: domain.Waiting}), 1)
				actual := f.order(t, order.ID)
				if actual.Status != string(domain.PendingPayment) || actual.PaidAmountFen != 0 || actual.CommissionAmountFen != 0 {
					t.Fatalf("restoring a QR code advanced the commercial order: %+v", actual)
				}
				assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: order.ID}), 0)
			})
		})
	}
}

// TestPaymentReopenPreservesConcurrentSuccess never replaces an attempt when a lookup or closure detects a real receipt.
func TestPaymentReopenPreservesConcurrentSuccess(t *testing.T) {
	for _, scenario := range []string{"paid-before-close", "paid-during-close", "close-conflict-paid"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, err := f.orders.Place(f.ctx, f.selection("reopen-"+scenario))
				requireNoError(t, err)
				remote := &reopenPaymentRemote{gatewayRemote: &gatewayRemote{}}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
				first, err := svc.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				switch scenario {
				case "paid-before-close":
					remote.payOnQuery = true
				case "paid-during-close":
					remote.payOnClose = true
				case "close-conflict-paid":
					remote.payOnClose, remote.closeErr = true, domain.Conflict()
				}
				recovered, err := svc.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				if recovered.Number != first.Number || recovered.Status != string(domain.Success) || recovered.CodeURL != "" || recovered.PayURL != "" {
					t.Fatalf("concurrent payment was hidden or another QR code was returned: %+v", recovered)
				}
				if len(remote.creates) != 2 || len(remote.payments) != 1 || scenario == "paid-before-close" && len(remote.closes) != 0 {
					t.Fatalf("successful original payment was closed or replaced: creates=%d remote=%d closes=%d", len(remote.creates), len(remote.payments), len(remote.closes))
				}
				actual := f.order(t, order.ID)
				if actual.Status != string(domain.PendingReview) || actual.PaidAmountFen != 2700 || actual.PaidGoodsAmountFen != 2500 || actual.CommissionAmountFen != 250 {
					t.Fatalf("concurrent receipt was not applied exactly once: %+v", actual)
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 1)
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: order.ID, EventKey: "paid:" + first.Number}), 1)
			})
		})
	}
}

// TestPaymentReopenUncertainClosureDoesNotReplace refuses additional payable orders until the original close is verified.
func TestPaymentReopenUncertainClosureDoesNotReplace(t *testing.T) {
	for _, scenario := range []string{"query-timeout", "close-timeout", "close-unknown", "post-close-query-timeout"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, err := f.orders.Place(f.ctx, f.selection("reopen-"+scenario))
				requireNoError(t, err)
				remote := &reopenPaymentRemote{gatewayRemote: &gatewayRemote{}}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
				_, err = svc.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				switch scenario {
				case "query-timeout":
					remote.queryErr = domain.Unavailable(nil)
				case "close-timeout":
					remote.closeErr = domain.Unavailable(nil)
				case "close-unknown":
					remote.unknownAfterClose = true
				case "post-close-query-timeout":
					remote.queryAfterCloseErr = true
				}
				recovered, err := svc.Create(f.ctx, order.ID, input)
				if scenario == "close-unknown" {
					requireNoError(t, err)
					if recovered.Status != string(domain.Unknown) || recovered.CodeURL != "" || recovered.PayURL != "" {
						t.Fatalf("unconfirmed close returned a payable credential: %+v", recovered)
					}
				} else if err == nil || bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("uncertain closure was accepted or mislabeled as invalid customer input: %+v", err)
				}
				if len(remote.creates) != 2 || len(remote.payments) != 1 || scenario == "query-timeout" && len(remote.closes) != 0 {
					t.Fatalf("uncertain original order was replaced: creates=%d remote=%d closes=%d", len(remote.creates), len(remote.payments), len(remote.closes))
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 1)
				actual := f.order(t, order.ID)
				if actual.Status != string(domain.PendingPayment) || actual.PaidAmountFen != 0 || actual.CommissionAmountFen != 0 {
					t.Fatalf("unconfirmed closure advanced payment facts: %+v", actual)
				}
			})
		})
	}
}

// TestPaymentReopenBoundsReplacement handles another idempotent reply without recursively replacing newly-created attempts.
func TestPaymentReopenBoundsReplacement(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("reopen-bounded"))
		requireNoError(t, err)
		remote := &reopenPaymentRemote{gatewayRemote: &gatewayRemote{}}
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
		first, err := svc.Create(f.ctx, order.ID, input)
		requireNoError(t, err)
		remote.missingFreshLaunch = true
		_, err = svc.Create(f.ctx, order.ID, input)
		requireCode(t, err, domain.CodeUnavailable)
		if len(remote.creates) != 3 || len(remote.closes) != 1 || len(remote.payments) != 2 || remote.closes[0] != first.Number {
			t.Fatalf("recovery recursively closed replacement attempts: creates=%d closes=%v remote=%d", len(remote.creates), remote.closes, len(remote.payments))
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 2)
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID, Status: domain.Waiting}), 1)
		if actual := f.order(t, order.ID); actual.Status != string(domain.PendingPayment) || actual.PaidAmountFen != 0 {
			t.Fatalf("missing replacement credentials changed commercial facts: %+v", actual)
		}
	})
}

// TestPaymentReopenRetainsOwnershipAndExpiry guards the recovery path with the original order scope and immutable channel.
func TestPaymentReopenRetainsOwnershipAndExpiry(t *testing.T) {
	for _, scenario := range []string{"other-customer", "expired", "different-channel"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, err := f.orders.Place(f.ctx, f.selection("reopen-"+scenario))
				requireNoError(t, err)
				remote := &reopenPaymentRemote{gatewayRemote: &gatewayRemote{}}
				svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
				_, err = svc.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				expected := domain.CodeConflict
				switch scenario {
				case "other-customer":
					svc, err = payservice.New(f.other, remote, orderactivity.New(), payservice.Config{})
					requireNoError(t, err)
					expected = domain.CodeNotFound
				case "expired":
					past := time.Now().UTC().Add(-time.Minute)
					_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
					requireNoError(t, err)
				case "different-channel":
					input.Channel = integration.ChannelAliWap
					expected = domain.CodePaymentChannelConflict
				}
				_, err = svc.Create(f.ctx, order.ID, input)
				requireCode(t, err, expected)
				if scenario == "different-channel" {
					message, ok := bizerr.As(err)
					if !ok || message.Params()["channel"] != string(integration.ChannelWXNative) || message.Params()["paymentNo"] != remote.creates[0].Number {
						t.Fatalf("channel conflict did not identify the authorized current attempt: %v", err)
					}
				}
				if len(remote.creates) != 1 || len(remote.closes) != 0 || len(remote.queries) != 0 {
					t.Fatalf("denied recovery touched gateway: creates=%d closes=%d queries=%d", len(remote.creates), len(remote.closes), len(remote.queries))
				}
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 1)
			})
		})
	}
}
