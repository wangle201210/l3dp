// This file verifies customer payment activity shares the real receipt transaction,
// stays independent from commercial optimistic locking, and ignores retries/non-success facts.

package integrationtest

import (
	"context"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// failingReceiptActivity returns an error after a real activity write to prove the whole receipt transaction rolls back.
type failingReceiptActivity struct{ orderactivity.Service }

func (a failingReceiptActivity) Record(ctx context.Context, orderID int64) error {
	if err := a.Service.Record(ctx, orderID); err != nil {
		return err
	}
	return domain.Unavailable(nil)
}

// activityOrder reads persisted producer effects without relying on the public unread projection being implemented first.
func activityOrder(t *testing.T, f *transactionFixture, id int64) *entity.Order {
	t.Helper()
	var row *entity.Order
	requireNoError(t, dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).Scan(&row))
	if row == nil {
		t.Fatal("activity order missing")
	}
	return row
}

// TestPaymentActivityAtomicity retains exactly one increment per new verified receipt, never per callback delivery.
func TestPaymentActivityAtomicity(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		if _, err := payservice.New(f.actor, f.remote, nil, payservice.Config{}); err == nil {
			t.Fatal("missing activity dependency was accepted")
		}
		order, err := f.orders.Place(f.ctx, f.selection("payment-activity"))
		requireNoError(t, err)
		created := activityOrder(t, f, order.ID)
		attempt, err := f.payments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		before := activityOrder(t, f, order.ID)
		if before.CustomerActivityVersion != created.CustomerActivityVersion || before.Version != created.Version {
			t.Fatal("opening an unpaid payment attempt invented customer activity")
		}
		paid := integration.PaymentResult{Number: attempt.Number, State: string(domain.Success), TransactionID: "gateway-" + attempt.Number, AmountFen: attempt.AmountFen, PaidAt: time.Now().UTC()}
		broken, err := payservice.New(f.actor, f.remote, failingReceiptActivity{Service: orderactivity.New()}, payservice.Config{})
		requireNoError(t, err)
		requireCode(t, broken.ApplyPayment(f.ctx, paid), domain.CodeUnavailable)
		rolledBack := activityOrder(t, f, order.ID)
		if rolledBack.CustomerActivityVersion != before.CustomerActivityVersion || rolledBack.Version != before.Version || rolledBack.Status != before.Status || rolledBack.PaidAmountFen != 0 {
			t.Fatalf("failed activity left commercial receipt or unread state: before=%+v after=%+v", before, rolledBack)
		}
		var stored *entity.Payment
		requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: attempt.ID}).Scan(&stored))
		if stored.Status != string(domain.Waiting) || stored.ProviderTradeNo != "" {
			t.Fatalf("failed activity left payment facts: %+v", stored)
		}
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: order.ID, EventType: domain.EventPaid}), 0)
		requireNoError(t, f.payments.ApplyPayment(f.ctx, paid))
		accepted := activityOrder(t, f, order.ID)
		if accepted.CustomerActivityVersion != before.CustomerActivityVersion+1 || accepted.Version != before.Version+1 {
			t.Fatalf("receipt activity missing or changed commercial version twice: before=%+v after=%+v", before, accepted)
		}
		requireNoError(t, f.payments.ApplyPayment(f.ctx, paid))
		requireNoError(t, f.payments.ApplyPayment(f.ctx, integration.PaymentResult{Number: paid.Number, State: string(domain.Waiting), AmountFen: paid.AmountFen}))
		contradiction := paid
		contradiction.TransactionID = "another-provider-transaction"
		requireCode(t, f.payments.ApplyPayment(f.ctx, contradiction), domain.CodeConflict)
		replayed := activityOrder(t, f, order.ID)
		if replayed.CustomerActivityVersion != accepted.CustomerActivityVersion || replayed.Version != accepted.Version {
			t.Fatalf("receipt retry or rejected fact created another customer activity: %+v", replayed)
		}
	})
}
