// This file proves confirmed-failed refunds stop polling and only verified same-payment full refunds can complete manual reconciliation.
package integrationtest

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// financialPermissions is an explicit per-test authorization owner; customer paths retain their original fixture actor.
type financialPermissions struct {
	access.Service
	grants map[string]bool
}

func (a financialPermissions) Operator(_ context.Context, permission string) (string, error) {
	if !a.grants[permission] {
		return "", domain.Denied()
	}
	return "financial-test", nil
}

// TestManualRefundReconciliation keeps original request history and rejects uncertain, partial or unrelated provider outcomes.
func TestManualRefundReconciliation(t *testing.T) {
	for _, scenario := range []string{"external-success", "original-success", "original-id-conflict", "failed", "processing", "partial", "wrong-payment", "missing-payment", "wrong-number", "missing-refund-id", "missing-time", "stale-version", "no-order-read", "no-financial-pay", "number-already-used", "transport-failure"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, paid, receipt := f.placeAndPay(t, "manual-refund-"+scenario)
				requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "退款前人工核实"))
				original := f.refundRow(t, o.ID)
				failed := integration.RefundResult{Number: original.RefundNo, PaymentID: receipt.TransactionID, RefundID: "failed-" + original.RefundNo, AmountFen: paid.AmountFen, State: string(domain.Failed)}
				requireNoError(t, f.payments.ApplyRefund(f.ctx, failed))
				original = f.refundRow(t, o.ID)
				proof := integration.RefundResult{Number: "ADM" + original.RefundNo, PaymentID: receipt.TransactionID, RefundID: "resolved-" + original.RefundNo, AmountFen: paid.AmountFen, State: string(domain.Success), RefundedAt: time.Now().UTC()}
				var (
					remote  = &gatewayRemote{}
					grants  = map[string]bool{"l3dp:orders:read": true, "l3dp:finance:pay": true}
					version = original.Version
				)
				switch scenario {
				case "original-success":
					proof.Number, proof.RefundID = original.RefundNo, original.ProviderRefundNo
				case "original-id-conflict":
					proof.Number = original.RefundNo
				case "failed":
					proof.State = string(domain.Failed)
				case "processing":
					proof.State = string(domain.Processing)
				case "partial":
					proof.AmountFen--
				case "wrong-payment":
					proof.PaymentID = "different-payment"
				case "missing-payment":
					proof.PaymentID = ""
				case "missing-refund-id":
					proof.RefundID = ""
				case "missing-time":
					proof.RefundedAt = time.Time{}
				case "stale-version":
					version--
				case "no-order-read":
					delete(grants, "l3dp:orders:read")
				case "no-financial-pay":
					delete(grants, "l3dp:finance:pay")
				case "transport-failure":
					remote.refundQueryErr = domain.Unavailable(nil)
				case "number-already-used":
					other, _, _ := f.placeAndPay(t, "manual-refund-other")
					requireNoError(t, f.orders.RequestRefund(f.ctx, other.ID, "other refund"))
					proof.Number = f.refundRow(t, other.ID).RefundNo
				}
				input := proof.Number
				if scenario == "wrong-number" {
					input = "another-query-number"
				}
				remote.refund = proof
				svc, err := payservice.New(financialPermissions{Service: f.actor, grants: grants}, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				err = svc.ReconcileRefund(f.ctx, o.ID, version, input)
				if scenario != "external-success" && scenario != "original-success" {
					if err == nil {
						t.Fatal("unverified or unauthorized input marked refund successful")
					}
					if row := f.refundRow(t, o.ID); row.Status != string(domain.Failed) || row.RefundNo != original.RefundNo || row.ProviderRefundNo != original.ProviderRefundNo || row.ResolutionRefundNo != "" || row.LastError == "" || f.order(t, o.ID).Status != string(domain.Refunding) {
						t.Fatalf("rejected reconciliation changed original facts: %+v", row)
					}
					if len(remote.refundCreates) != 0 {
						t.Fatal("manual handling issued a new refund")
					}
					return
				}
				requireNoError(t, err)
				row := f.refundRow(t, o.ID)
				if row.Status != string(domain.Success) || row.RefundNo != original.RefundNo || row.ResolutionRefundNo != input || row.ProviderRefundNo != proof.RefundID || row.AmountFen != paid.AmountFen || f.order(t, o.ID).Status != string(domain.Refunded) || len(remote.refundCreates) != 0 {
					t.Fatalf("provider-backed full reconciliation lost original facts: %+v", row)
				}
				requireNoError(t, svc.ReconcileRefund(f.ctx, o.ID, version, input))
				requireNoError(t, svc.ApplyRefund(f.ctx, proof))
				requireNoError(t, svc.ApplyRefund(f.ctx, failed))
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefundFailed}), 1)
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefunded}), 1)
				var event *entity.OrderEvent
				requireNoError(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefundReconciled}).Scan(&event))
				if event == nil || event.ToStatus != string(domain.Refunded) || event.OperatorId != "financial-test" {
					t.Fatalf("manual event lost actor/result: %+v", event)
				}
				var payload map[string]any
				requireNoError(t, json.Unmarshal([]byte(event.Detail), &payload))
				if payload["originalRefundNo"] != original.RefundNo || payload["observedRefundNo"] != input {
					t.Fatal("original/provider evidence was not retained")
				}
				if scenario == "external-success" {
					late := failed
					late.State, late.RefundedAt = string(domain.Success), time.Now().UTC()
					requireNoError(t, svc.ApplyRefund(f.ctx, late))
					requireNoError(t, svc.ApplyRefund(f.ctx, late))
					assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefundAttention}), 1)
					if latest := f.refundRow(t, o.ID); latest.ProviderRefundNo != proof.RefundID || latest.ResolutionRefundNo != input {
						t.Fatal("late original receipt replaced reconciled evidence")
					}
					for _, view := range []ordering.View{ordering.Customer, ordering.Merchant, ordering.Platform} {
						detail, err := f.orders.Get(f.ctx, o.ID, view)
						requireNoError(t, err)
						events := make(map[domain.EventType]int)
						for _, event := range detail.Events {
							events[domain.EventType(event.Type)]++
						}
						private := 0
						if view == ordering.Platform {
							private = 1
						}
						if events[domain.EventRefunded] != 1 || events[domain.EventRefundAttention] != private || events[domain.EventRefundReconciled] != private {
							t.Errorf("%s refund timeline: %v", view, events)
						}
					}
				}
			})
		})
	}
}

// TestRefundProviderIdentity requires each original refund to keep its first authenticated gateway ID.
func TestRefundProviderIdentity(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, paid, receipt := f.placeAndPay(t, "refund-provider-id")
		isolateRecoveryQueues(t, f, order.ID, 0)
		requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, "同号核对"))
		original := f.refundRow(t, order.ID)
		fact := integration.RefundResult{Number: original.RefundNo, PaymentID: receipt.TransactionID, AmountFen: paid.AmountFen, RefundID: "gateway-a", State: string(domain.Processing)}
		requireNoError(t, f.payments.ApplyRefund(f.ctx, fact))
		before := f.refundRow(t, order.ID)
		for _, state := range []domain.Status{domain.Success, domain.Failed, domain.Processing, domain.Created} {
			conflict := fact
			conflict.RefundID, conflict.State = "gateway-b", string(state)
			if state == domain.Success {
				conflict.RefundedAt = time.Now().UTC()
			}
			requireCode(t, f.payments.ApplyRefund(f.ctx, conflict), domain.CodeConflict)
		}
		after := f.refundRow(t, order.ID)
		if after.ProviderRefundNo != fact.RefundID || after.Status != before.Status || after.Version != before.Version || f.order(t, order.ID).Status != string(domain.Refunding) {
			t.Fatalf("conflicting gateway ID changed persisted facts: %+v", after)
		}
		fact.State, fact.RefundedAt = string(domain.Success), time.Now().UTC()
		// A worker that gets the same conflict should only query, preserving the original ID and one warning.
		remote := &gatewayRemote{refund: fact}
		remote.refund.RefundID = "gateway-b"
		svc, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		past := time.Now().UTC().Add(-time.Minute)
		_, err = dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: original.Id}).Data(do.Refund{NextActionAt: &past}).Update()
		requireNoError(t, err)
		requireCode(t, svc.ProcessRefunds(f.ctx, 10), domain.CodeConflict)
		after = f.refundRow(t, order.ID)
		if len(remote.refundCreates) != 0 || len(remote.refundQueries) != 1 || after.Status != before.Status || after.ProviderRefundNo != fact.RefundID {
			t.Fatalf("recovery replaced or resubmitted an acknowledged refund: %+v", after)
		}
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: order.ID, EventType: domain.EventRefundAttention}), 1)
		requireNoError(t, f.payments.ApplyRefund(f.ctx, fact))
		if f.order(t, order.ID).Status != string(domain.Refunded) {
			t.Fatal("the original verified refund could not finish")
		}
	})
}

// TestConfirmedRefundFailureStopsPolling proves repeated host ticks leave diagnostic and request history intact.
func TestConfirmedRefundFailureStopsPolling(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, paid, receipt := f.placeAndPay(t, "refund-stops-polling")
		requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "failure poll boundary"))
		row := f.refundRow(t, o.ID)
		requireNoError(t, f.payments.ApplyRefund(f.ctx, integration.RefundResult{Number: row.RefundNo, PaymentID: receipt.TransactionID, RefundID: "failed-id", AmountFen: paid.AmountFen, State: string(domain.Failed)}))
		row = f.refundRow(t, o.ID)
		isolateRecoveryQueues(t, f, o.ID, 0)
		past := time.Now().UTC().Add(-time.Hour)
		_, err := dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: row.Id}).Data(do.Refund{NextActionAt: &past}).Update()
		requireNoError(t, err)
		remote := &gatewayRemote{}
		svc, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		for range 3 {
			requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
		}
		current := f.refundRow(t, o.ID)
		if current.Status != string(domain.Failed) || current.LastError != row.LastError || current.Version != row.Version || len(remote.refundQueries) != 0 || len(remote.refundCreates) != 0 {
			t.Fatalf("terminal failed refund kept polling or lost warning: %+v", current)
		}
	})
}
