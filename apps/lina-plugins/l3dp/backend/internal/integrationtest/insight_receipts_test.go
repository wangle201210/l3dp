// This file proves late verified cash never duplicates commercial goods or commission in the dashboard.
// All orders and payment transitions use their real owners inside rollback-only PostgreSQL fixtures.

package integrationtest

import (
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/insight"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// TestDashboardLateReceipts separates each cash receipt from the order's one accepted payment snapshot.
func TestDashboardLateReceipts(t *testing.T) {
	for _, scenario := range []string{"same-day", "previous-day", "outside-window", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				var (
					now    = time.Now().UTC()
					remote = &gatewayRemote{}
				)
				payments, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				dashboard, err := insight.New(f.actor)
				requireNoError(t, err)
				o, err := f.orders.Place(f.ctx, f.selection("dashboard-"+scenario))
				requireNoError(t, err)
				first, err := payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
				requireNoError(t, err)
				requireNoError(t, payments.Close(f.ctx, o.ID))
				if scenario == "cancelled" {
					requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
				} else {
					second, err := payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelAliWap, ClientIP: "203.0.113.8"})
					requireNoError(t, err)
					at := now
					if scenario == "previous-day" {
						at = now.Add(-24 * time.Hour)
					} else if scenario == "outside-window" {
						at = now.Add(-8 * 24 * time.Hour)
					}
					requireNoError(t, payments.ApplyPayment(f.ctx, integration.PaymentResult{Number: second.Number, State: string(domain.Success), TransactionID: "gateway-" + second.Number, AmountFen: 2700, PaidAt: at}))
				}
				before, err := dashboard.Shop(f.ctx)
				requireNoError(t, err)
				platformBefore, err := dashboard.Platform(f.ctx)
				requireNoError(t, err)
				late := integration.PaymentResult{Number: first.Number, State: string(domain.Success), TransactionID: "gateway-" + first.Number, AmountFen: 2700, PaidAt: now}
				requireNoError(t, payments.ApplyPayment(f.ctx, late))
				// A replay of the same receipt is still one cash fact.
				requireNoError(t, payments.ApplyPayment(f.ctx, late))
				after, err := dashboard.Shop(f.ctx)
				requireNoError(t, err)
				if after.Today.ReceivedFen != before.Today.ReceivedFen+2700 || after.Last7Days.ReceivedFen != before.Last7Days.ReceivedFen+2700 {
					t.Fatalf("late receipt was omitted or counted twice: before=%+v after=%+v", before.Snapshot, after.Snapshot)
				}
				if after.Today.PaidGoodsFen != before.Today.PaidGoodsFen || after.Last7Days.PaidGoodsFen != before.Last7Days.PaidGoodsFen || after.Today.CommissionFen != before.Today.CommissionFen || after.Last7Days.CommissionFen != before.Last7Days.CommissionFen {
					t.Fatalf("late cash duplicated commercial goods or commission: before=%+v after=%+v", before.Snapshot, after.Snapshot)
				}
				for i := range before.Daily {
					if after.Daily[i].PaidGoodsFen != before.Daily[i].PaidGoodsFen || after.Daily[i].CommissionFen != before.Daily[i].CommissionFen {
						t.Fatalf("late receipt moved the accepted order to another business day: before=%+v after=%+v", before.Daily, after.Daily)
					}
				}
				if scenario == "same-day" || scenario == "previous-day" {
					if after.Last7Days.PaidGoodsFen != 2500 || after.Last7Days.CommissionFen != 250 {
						t.Fatalf("accepted order snapshot missing: %+v", after.Last7Days)
					}
				} else if after.Last7Days.PaidGoodsFen != 0 || after.Last7Days.CommissionFen != 0 {
					t.Fatalf("unaccepted or out-of-window order became current business: %+v", after.Last7Days)
				}
				all, err := dashboard.Platform(f.ctx)
				requireNoError(t, err)
				other, err := insight.New(f.other)
				requireNoError(t, err)
				// Platform aggregates obey the same cash/commercial split as the exact merchant view.
				if all.Today.ReceivedFen != platformBefore.Today.ReceivedFen+2700 || all.Last7Days.PaidGoodsFen != platformBefore.Last7Days.PaidGoodsFen || all.Last7Days.CommissionFen != platformBefore.Last7Days.CommissionFen {
					t.Fatalf("platform duplicated commercial facts: before=%+v after=%+v", platformBefore.Snapshot, all.Snapshot)
				}
				if _, err := other.Shop(f.ctx); err == nil {
					t.Fatal("unmapped account accessed a shop dashboard")
				}
			})
		})
	}
}
