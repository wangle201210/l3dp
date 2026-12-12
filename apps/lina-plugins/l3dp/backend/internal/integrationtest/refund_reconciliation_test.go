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
	for _, scenario := range []string{"external-success", "original-success", "failed", "processing", "partial", "wrong-payment", "missing-payment", "wrong-number", "missing-refund-id", "missing-time", "stale-version", "no-order-read", "no-financial-pay", "number-already-used", "transport-failure"} {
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
					if row := f.refundRow(t, o.ID); row.Status != string(domain.Failed) || row.RefundNo != original.RefundNo || row.ResolutionRefundNo != "" || row.LastError == "" || f.order(t, o.ID).Status != string(domain.Refunding) {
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
				}
			})
		})
	}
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
