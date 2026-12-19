// This file verifies the reprint request lifecycle and merchant cutoff
// with real database locks and rollback-only transactions.

package integrationtest

import (
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// TestDamagedPieces covers non-refundable pieces, replay, review after expiry and settlement holds.
func TestDamagedPieces(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, _, _ := f.placeAndPay(t, "damaged-pieces")
		id := o.ID
		at := time.Now().UTC().Add(-time.Hour)
		_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).Data(do.Order{FactoryId: f.factoryID, AssignedAt: &at, ReviewedAt: &at, ReviewedBy: f.actor.user, ReviewStatus: domain.ReviewApproved, ProductionStartedAt: &at, ProductionFinishedAt: &at, DeliveredAt: &at, Status: domain.Shipped}).Update()
		requireNoError(t, err)
		order := f.order(t, id)
		requireNoError(t, f.orders.Complete(f.ctx, id, order.Version, ordering.Customer))
		svc, err := support.New(f.actor, transactionUsers{}, orderactivity.New())
		requireNoError(t, err)
		get := func() ordering.Detail {
			t.Helper()
			detail, err := f.orders.Get(f.ctx, id, ordering.Customer)
			requireNoError(t, err)
			return detail
		}
		prev := get()
		if prev.AfterSaleDeadline != prev.Order.DeliveredAt+domain.AfterSaleWindow.Milliseconds() || prev.Items[0].AvailableQuantity != 2 || !prev.Items[0].ReprintAvailable {
			t.Fatalf("bad initial availability: %+v", prev)
		}
		claim := support.CreateInput{OrderID: id, Kind: support.AfterSale, Title: "快递破损", AfterSaleType: domain.AfterSaleReprint,
			MessageInput:   support.MessageInput{Content: "两种材料各坏了一件", ClientMessageKey: f.code},
			AfterSaleItems: []support.ClaimLine{{OrderItemID: prev.Items[0].ID, Quantity: 1}, {OrderItemID: prev.Items[1].ID, Quantity: 1}}}
		forbidden := claim
		forbidden.AfterSaleType = "refund"
		_, err = svc.Create(f.ctx, forbidden)
		requireCode(t, err, domain.CodeInvalid)
		requireCode(t, f.orders.RequestRefund(f.ctx, id, "受损退款"), domain.CodeConflict)
		for _, lines := range [][]support.ClaimLine{nil, {claim.AfterSaleItems[0], claim.AfterSaleItems[0]}, {{OrderItemID: prev.Items[0].ID, Quantity: 3}}, {{OrderItemID: prev.Items[0].ID, Quantity: 0}}, {{OrderItemID: prev.Items[1].ID + 10, Quantity: 1}}} {
			invalid := claim
			invalid.AfterSaleItems = lines
			if _, err := svc.Create(f.ctx, invalid); err == nil {
				t.Fatalf("accepted bad selection %+v", lines)
			}
		}
		other, err := support.New(f.other, transactionUsers{}, orderactivity.New())
		requireNoError(t, err)
		_, err = other.Create(f.ctx, claim)
		requireCode(t, err, domain.CodeNotFound)
		// Completion never starts a fresh window. A new claim at exactly 72 hours is late.
		expired := time.Now().UTC().Add(-domain.AfterSaleWindow)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).Data(do.Order{DeliveredAt: &expired}).Update()
		requireNoError(t, err)
		_, err = svc.Create(f.ctx, claim)
		requireCode(t, err, domain.CodeConflict)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).Data(do.Order{DeliveredAt: &at}).Update()
		requireNoError(t, err)
		ticket, err := svc.Create(f.ctx, claim)
		requireNoError(t, err)
		again, err := svc.Create(f.ctx, claim)
		requireNoError(t, err)
		if again != ticket || get().Items[0].AvailableQuantity != 1 || get().AfterSaleTicketID != ticket {
			t.Fatal("retry reserved twice or lost open request")
		}
		changed := claim
		changed.AfterSaleItems = claim.AfterSaleItems[:1]
		_, err = svc.Create(f.ctx, changed)
		requireCode(t, err, domain.CodeConflict)
		claim.ClientMessageKey += "next"
		_, err = svc.Create(f.ctx, claim)
		requireCode(t, err, domain.CodeConflict)
		request, err := svc.PlatformTicket(f.ctx, ticket)
		requireNoError(t, err)
		closed := support.Closed
		requireCode(t, svc.Update(f.ctx, ticket, support.UpdateInput{EditToken: request.EditToken, Status: &closed}), domain.CodeConflict)
		decision := support.Decision{EditToken: request.EditToken, State: domain.AfterSaleRejected, Resolution: "请确认数量"}
		requireNoError(t, svc.Decide(f.ctx, ticket, decision))
		if get().Items[0].AvailableQuantity != 2 {
			t.Fatal("rejection retained items")
		}
		ticket, err = svc.Create(f.ctx, claim)
		requireNoError(t, err)
		request, err = svc.PlatformTicket(f.ctx, ticket)
		requireNoError(t, err)
		decision = support.Decision{EditToken: request.EditToken, State: domain.AfterSaleApproved}
		past := time.Now().UTC().AddDate(0, 0, -30)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).Data(do.Order{DeliveredAt: &past, CompletedAt: &past}).Update()
		requireNoError(t, err)
		requireNoError(t, svc.Decide(f.ctx, ticket, decision))
		requireCode(t, svc.Decide(f.ctx, ticket, decision), domain.CodeConflict)
		zone, err := time.LoadLocation("Asia/Shanghai")
		requireNoError(t, err)
		now := time.Now().In(zone)
		last := now.AddDate(0, 0, -(int(now.Weekday())+6)%7-14).Format(time.DateOnly)
		frozen, err := f.finance.Generate(f.ctx, f.actor.shop, last)
		requireNoError(t, err)
		if frozen.OrderCount != 0 {
			t.Fatal("pending reprint entered settlement")
		}
		assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: id}), 0)
		if get().Order.CommissionAmountFen != 250 {
			t.Fatal("reprint changed the original commission")
		}
	})
}
