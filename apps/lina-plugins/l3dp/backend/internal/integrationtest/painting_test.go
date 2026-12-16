// These rollback-only tests cover painting quotes, delayed payment, cancellation and full refunds.

package integrationtest

import (
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// TestPaintingQuoteLifecycle verifies that the gateway sees only the final total and commission excludes painting.
func TestPaintingQuoteLifecycle(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		in := f.selection("paint")
		in.Painting = true
		o, err := f.orders.Place(f.ctx, in)
		requireNoError(t, err)
		if o.Status != "pending_painting" || !o.Painting || o.PaymentExpiresAt != 0 || o.TotalAmountFen != 2700 {
			t.Fatalf("waiting %+v", o)
		}
		attempt := payment.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
		_, err = f.payments.Create(f.ctx, o.ID, attempt)
		requireCode(t, err, domain.CodeConflict)
		if len(f.remote.payments) != 0 {
			t.Fatal("gateway called before confirmation")
		}
		requireCode(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version, 0), domain.CodeInvalid)
		requireCode(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version+1, 500), domain.CodeConflict)
		past := time.Now().UTC().Add(-5 * 24 * time.Hour)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{CreatedAt: &past}).Update()
		requireNoError(t, err)
		now := time.Now().UTC()
		requireNoError(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version, 800))
		requireCode(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version, 800), domain.CodeConflict)
		o, err = f.orders.Place(f.ctx, in)
		requireNoError(t, err)
		if o.Status != "pending_payment" || o.PaintingAmountFen != 800 || o.TotalAmountFen != 3500 || o.PaymentExpiresAt < now.Add(72*time.Hour).UnixMilli() {
			t.Fatalf("quote %+v", o)
		}
		requireCode(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version, 900), domain.CodeConflict)
		requireNoError(t, f.payments.ProcessExpired(f.ctx, 10))
		p, err := f.payments.Create(f.ctx, o.ID, attempt)
		requireNoError(t, err)
		if p.AmountFen != 3500 || len(f.remote.payments) != 1 || f.remote.payments[0].AmountFen != 3500 {
			t.Fatal("wrong combined payment")
		}
		requireNoError(t, f.payments.ApplyPayment(f.ctx, integration.PaymentResult{Number: p.Number, State: string(domain.Success), TransactionID: "gateway-" + p.Number, AmountFen: 3500, PaidAt: time.Now().UTC()}))
		paid := f.order(t, o.ID)
		if paid.PaidAmountFen != 3500 || paid.PaidGoodsAmountFen != 2500 || paid.CommissionAmountFen != 250 {
			t.Fatalf("paid %+v", paid)
		}
		requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "cancel before review"))
		if f.refundRow(t, o.ID).AmountFen != 3500 {
			t.Fatal("painting omitted from refund")
		}
	})
}

// TestPaintingCancellation keeps cancellation and quoting mutually exclusive.
func TestPaintingCancellation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		in := f.selection("cancel-paint")
		in.PaintingFileIDs = []string{"1"}
		_, err := f.orders.Place(f.ctx, in)
		requireCode(t, err, domain.CodeInvalid)
		in.Painting = true
		in.PaintingFileIDs = []string{"1", "2", "3", "4"}
		_, err = f.orders.Place(f.ctx, in)
		requireCode(t, err, domain.CodeInvalid)
		in.PaintingFileIDs = nil
		o, err := f.orders.Place(f.ctx, in)
		requireNoError(t, err)
		requireNoError(t, f.payments.Close(f.ctx, o.ID))
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer))
		requireCode(t, f.orders.QuotePainting(f.ctx, o.ID, o.Version, 500), domain.CodeConflict)
		if f.order(t, o.ID).Status != "cancelled" {
			t.Fatal("cancelled order reopened")
		}
		normal, err := f.orders.Place(f.ctx, f.selection("plain"))
		requireNoError(t, err)
		requireCode(t, f.orders.QuotePainting(f.ctx, normal.ID, normal.Version, 500), domain.CodeConflict)
	})
}
