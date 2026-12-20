// These rollback-only tests use the original ordering and shipping services with
// a local carrier substitute. A replacement parcel must never mutate the original.
package integrationtest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// shippingOnly models a platform logistics operator without customer-support access.
type shippingOnly struct{ transactionAccess }

// Operator intentionally withholds customer-support permissions while retaining shipping access.
func (a shippingOnly) Operator(ctx context.Context, permission string) (string, error) {
	if permission == "l3dp:support:read" {
		return "", domain.Denied()
	}
	return a.transactionAccess.Operator(ctx, permission)
}

// TestAfterSaleShipping verifies that only the approved reprint can be sent, and
// validates idempotent customer delivery for both confirmed and unconfirmed orders.
func TestAfterSaleShipping(t *testing.T) {
	for _, status := range []domain.Status{domain.Shipped, domain.Completed} {
		t.Run(string(status), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order := sfPendingShipmentOrder(t, f, "reprint-original")
				_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PricingSnapshot: `{"shippingProduct":"2"}`}).Update()
				requireNoError(t, err)
				at := time.Now().UTC().Truncate(time.Second).Add(-12 * time.Hour)
				input := logistics.Request{Package: []byte(`{"weightKg":"0.12","parcelQty":1,"cargoName":"模型"}`), PickupStart: at.Add(-time.Hour).UnixMilli()}
				original, err := f.logistics.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(original, domain.Delivered, at)))
				order = f.order(t, order.ID)
				if status == domain.Completed {
					requireNoError(t, f.orders.Complete(f.ctx, order.ID, order.Version, ordering.Customer))
					order = f.order(t, order.ID)
				}
				cases, err := support.New(f.actor, transactionUsers{}, orderactivity.New())
				requireNoError(t, err)
				detail, err := f.orders.Get(f.ctx, order.ID, ordering.Customer)
				requireNoError(t, err)
				ticketID, err := cases.Create(f.ctx, support.CreateInput{
					OrderID: order.ID, Kind: support.AfterSale, Title: "受损补印",
					AfterSaleType:  domain.AfterSaleReprint,
					AfterSaleItems: []support.ClaimLine{{OrderItemID: detail.Items[0].ID, Quantity: 1}},
					MessageInput:   support.MessageInput{ClientMessageKey: f.code, Content: "请补印受损件"},
				})
				requireNoError(t, err)
				// Check the SQL lock order in both operations without scheduling-dependent sleeps.
				claim, err := cases.PlatformTicket(f.ctx, ticketID)
				requireNoError(t, err)
				checkClaimLocks(t, f.ctx, func(ctx context.Context) error {
					_, err := cases.CustomerSend(ctx, ticketID, support.MessageInput{ClientMessageKey: f.code + "-extra", Content: "补充破损说明"})
					return err
				})
				checkClaimLocks(t, f.ctx, func(ctx context.Context) error {
					return cases.Decide(ctx, ticketID, support.Decision{EditToken: claim.EditToken, State: domain.AfterSaleApproved, Resolution: "已核实"})
				})
				_, err = f.logistics.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeConflict)
				input.TicketID = ticketID
				input.PickupStart = time.Now().Add(time.Hour).UnixMilli()
				_, err = f.logistics.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeConflict)
				claim, err = cases.PlatformTicket(f.ctx, ticketID)
				requireNoError(t, err)
				requireNoError(t, cases.Decide(f.ctx, ticketID, support.Decision{EditToken: claim.EditToken, State: domain.AfterSaleReady}))
				unauthorized, err := logistics.New(shippingOnly{f.actor}, f.orders, f.remote)
				requireNoError(t, err)
				_, err = unauthorized.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeDenied)
				_, err = unauthorized.GetForTicket(f.ctx, order.ID, ticketID, ordering.Platform)
				requireCode(t, err, domain.CodeDenied)
				_, err = f.logistics.GetForTicket(f.ctx, order.ID, ticketID, ordering.Merchant)
				requireCode(t, err, domain.CodeDenied)
				_, err = f.logistics.GetForTicket(f.ctx, order.ID, ticketID+1, ordering.Customer)
				requireCode(t, err, domain.CodeNotFound)
				otherOrders, err := ordering.New(f.other, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
				requireNoError(t, err)
				other, err := logistics.New(f.other, otherOrders, f.remote)
				requireNoError(t, err)
				_, err = other.GetForTicket(f.ctx, order.ID, ticketID, ordering.Customer)
				requireCode(t, err, domain.CodeNotFound)
				info, err := f.logistics.GetForTicket(f.ctx, order.ID, ticketID, ordering.Platform)
				requireNoError(t, err)
				if info.Shipment.ID != 0 || info.ShippingProduct != "2" || len(f.remote.shipments) != 1 {
					t.Fatal("empty reprint projection exposed original tracking or unauthorized dispatch reached carrier")
				}
				first, err := f.logistics.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				requireCode(t, unauthorized.Cancel(f.ctx, first.ID), domain.CodeDenied)
				requireCode(t, unauthorized.Handover(f.ctx, first.ID), domain.CodeDenied)
				_, err = unauthorized.Retry(f.ctx, first.ID)
				requireCode(t, err, domain.CodeDenied)
				cancellation, err := logistics.New(f.actor, f.orders, &dispatchCarrier{onCancel: func() {}})
				requireNoError(t, err)
				requireNoError(t, cancellation.Cancel(f.ctx, first.ID))
				_, err = f.logistics.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeConflict)
				input.PreviousShipmentID = first.ID
				// An uncertain replacement must recover on its own request number, never the original.
				offline, err := logistics.New(f.actor, f.orders, &dispatchCarrier{timeout: true})
				requireNoError(t, err)
				_, err = offline.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeUnavailable)
				pending, err := f.logistics.GetForTicket(f.ctx, order.ID, ticketID, ordering.Platform)
				requireNoError(t, err)
				if pending.Shipment.Status != string(domain.Unknown) {
					t.Fatal("missing pending replacement")
				}
				past := time.Now().UTC().Add(-2 * time.Minute)
				_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: pending.Shipment.ID}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
				requireNoError(t, err)
				remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: pending.Shipment.RequestNo, State: string(domain.Failed)}}
				restarted, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				parcel, err := restarted.Retry(f.ctx, pending.Shipment.ID)
				requireNoError(t, err)
				if len(remote.created) != 1 || remote.created[0].Number != pending.Shipment.RequestNo || remote.created[0].Product != "2" || parcel.ID != pending.Shipment.ID {
					t.Fatal("replacement retry lost original terms or identifiers")
				}
				if parcel.TicketID != ticketID || parcel.RequestNo == original.RequestNo || parcel.ID == first.ID || len(f.remote.shipments) != 2 {
					t.Fatal("replacement booking did not preserve separate identity")
				}
				same, err := restarted.Create(f.ctx, order.ID, input)
				requireNoError(t, err)
				if same.ID != parcel.ID || len(remote.created) != 1 {
					t.Fatal("duplicate creation sent another replacement")
				}
				requireNoError(t, f.logistics.Handover(f.ctx, parcel.ID))
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(parcel, domain.PickedUp, at.Add(time.Hour))))
				assertRows(t, dao.ServiceTicket.Ctx(f.ctx).Where(do.ServiceTicket{Id: ticketID, AfterSaleState: domain.AfterSaleReady}), 1)
				// A failed event insert must roll back the ticket transition, too.
				delivery := routeResult(parcel, domain.Delivered, at.Add(3*time.Hour))
				delivery.Events[0].Key = ""
				requireCode(t, f.logistics.Apply(f.ctx, delivery), domain.CodeInvalid)
				assertRows(t, dao.ServiceTicket.Ctx(f.ctx).Where(do.ServiceTicket{Id: ticketID, AfterSaleState: domain.AfterSaleReady}), 1)
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(parcel, domain.Delivered, at.Add(3*time.Hour))))
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(parcel, domain.Delivered, at.Add(4*time.Hour))))
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(original, domain.Delivered, at.Add(5*time.Hour))))
				_, err = f.logistics.Create(f.ctx, order.ID, input)
				requireCode(t, err, domain.CodeConflict)
				var ticket *entity.ServiceTicket
				requireNoError(t, dao.ServiceTicket.Ctx(f.ctx).Where(do.ServiceTicket{Id: ticketID}).Scan(&ticket))
				if ticket == nil || ticket.AfterSaleState != string(domain.AfterSaleDone) || ticket.Status != string(domain.Closed) || ticket.ClosedAt == nil {
					t.Fatalf("delivery did not close reprint ticket: %+v", ticket)
				}
				for _, view := range []ordering.View{ordering.Platform, ordering.Customer} {
					reprint, err := f.logistics.GetForTicket(f.ctx, order.ID, ticketID, view)
					requireNoError(t, err)
					if reprint.Shipment.ID != parcel.ID || reprint.Shipment.DeliveredAt != at.Add(3*time.Hour).UnixMilli() || len(reprint.Events) != 2 {
						t.Fatalf("invalid reprint history: %+v", reprint)
					}
				}
				for _, view := range []ordering.View{ordering.Platform, ordering.Customer, ordering.Merchant} {
					initial, err := f.logistics.Get(f.ctx, order.ID, view)
					requireNoError(t, err)
					if initial.Shipment.ID != original.ID || initial.Shipment.DeliveredAt != at.UnixMilli() || initial.Shipment.TicketID != 0 {
						t.Fatal("original shipment was replaced")
					}
				}
				current := f.order(t, order.ID)
				if current.Status != string(status) || current.Version != order.Version || current.DeliveredAt != order.DeliveredAt || current.CompletedAt != order.CompletedAt {
					t.Fatal("replacement touched original commercial timeline")
				}
				if status == domain.Completed {
					zone, err := time.LoadLocation("Asia/Shanghai")
					requireNoError(t, err)
					local := time.Now().In(zone)
					day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
					cutoff := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
					historical := cutoff.UTC().AddDate(0, 0, -12)
					_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{DeliveredAt: &historical, CompletedAt: &historical}).Update()
					requireNoError(t, err)
					// Recovery must skip a reprint closed this week even without an earlier statement.
					requireNoError(t, f.finance.GenerateClosedWeek(f.ctx))
					assertRows(t, dao.Settlement.Ctx(f.ctx).Where(do.Settlement{ShopId: f.actor.shop}), 0)
					// Move only business timestamps. Monday midnight belongs to the following period.
					closed := cutoff.UTC().AddDate(0, 0, -7)
					_, err = dao.ServiceTicket.Ctx(f.ctx).Where(do.ServiceTicket{Id: ticketID}).Data(do.ServiceTicket{ClosedAt: &closed}).Update()
					requireNoError(t, err)
					earlier, err := f.finance.Generate(f.ctx, f.actor.shop, cutoff.AddDate(0, 0, -14).Format(time.DateOnly))
					requireNoError(t, err)
					if earlier.OrderCount != 0 || earlier.CommissionFen != 0 {
						t.Fatalf("reprint settled before its closing period: %+v", earlier)
					}
					sheet, err := f.finance.Generate(f.ctx, f.actor.shop, "")
					requireNoError(t, err)
					if sheet.OrderCount != 1 || sheet.CommissionFen != order.CommissionAmountFen {
						t.Fatalf("unexpected commission after reprint: %+v", sheet)
					}
					again, err := f.finance.Generate(f.ctx, f.actor.shop, "")
					requireNoError(t, err)
					if again.ID != sheet.ID {
						t.Fatal("duplicate settlement after reprint")
					}
				}
			})
		})
	}
}

// checkClaimLocks guards against deadlocks between a customer message and an operator decision.
func checkClaimLocks(t *testing.T, ctx context.Context, run func(context.Context) error) {
	t.Helper()
	statements, err := gdb.CatchSQL(ctx, run)
	requireNoError(t, err)
	var locked []string
	for _, sql := range statements {
		sql = strings.ToLower(strings.ReplaceAll(sql, `"`, ""))
		if strings.Contains(sql, "for update") {
			locked = append(locked, sql)
		}
	}
	if len(locked) < 2 || !strings.Contains(locked[0], "from "+dao.Order.Table()+" ") || !strings.Contains(locked[1], "from "+dao.ServiceTicket.Table()+" ") {
		t.Fatalf("expected order lock before ticket lock, got %v", locked)
	}
}

// TestReprintException covers both outcomes with isolated carrier fixtures. Late delivery
// on the retired tracking number must not finish a second attempt or falsify receipt.
func TestReprintException(t *testing.T) {
	for _, scenario := range []string{"close-before-rebooking", "rebook-and-close"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order := sfPendingShipmentOrder(t, f, "exception-original")
				at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
				in := logistics.Request{Product: "2", Package: []byte(`{"weightKg":"0.12","parcelQty":1,"cargoName":"模型"}`), PickupStart: at.Add(-time.Hour).UnixMilli()}
				original, err := f.logistics.Create(f.ctx, order.ID, in)
				requireNoError(t, err)
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(original, domain.Delivered, at)))
				order = f.order(t, order.ID)
				cases, err := support.New(f.actor, transactionUsers{}, orderactivity.New())
				requireNoError(t, err)
				detail, err := f.orders.Get(f.ctx, order.ID, ordering.Customer)
				requireNoError(t, err)
				ticketID, err := cases.Create(f.ctx, support.CreateInput{
					OrderID: order.ID, Kind: support.AfterSale, Title: "补寄异常", AfterSaleType: domain.AfterSaleReprint,
					AfterSaleItems: []support.ClaimLine{{OrderItemID: detail.Items[0].ID, Quantity: 1}},
					MessageInput:   support.MessageInput{ClientMessageKey: f.code, Content: "请补印受损件"},
				})
				requireNoError(t, err)
				for _, state := range []domain.AfterSaleState{domain.AfterSaleApproved, domain.AfterSaleReady} {
					claim, e := cases.PlatformTicket(f.ctx, ticketID)
					requireNoError(t, e)
					requireNoError(t, cases.Decide(f.ctx, ticketID, support.Decision{EditToken: claim.EditToken, State: state, Resolution: "同意按原规格补印"}))
				}
				unauthorized, err := logistics.New(shippingOnly{f.actor}, f.orders, f.remote)
				requireNoError(t, err)
				in.TicketID = ticketID
				parcel, err := f.logistics.Create(f.ctx, order.ID, in)
				requireNoError(t, err)
				incident := logistics.ExceptionInput{TicketID: ticketID, Version: &parcel.Version, Action: logistics.Rebook, Reason: "仅平台可见的核查单号"}
				requireCode(t, f.logistics.ReprintException(f.ctx, original.ID, incident), domain.CodeNotFound)
				requireCode(t, f.logistics.ReprintException(f.ctx, parcel.ID, incident), domain.CodeConflict)
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(parcel, domain.PickedUp, at)))
				requireCode(t, f.logistics.ReprintException(f.ctx, parcel.ID, incident), domain.CodeConflict)
				read := func() logistics.Shipment {
					t.Helper()
					info, e := f.logistics.GetForTicket(f.ctx, order.ID, ticketID, ordering.Platform)
					requireNoError(t, e)
					return info.Shipment
				}
				parcel = read()
				requireCode(t, unauthorized.ReprintException(f.ctx, parcel.ID, incident), domain.CodeDenied)
				blank := incident
				blank.Reason = "   "
				requireCode(t, f.logistics.ReprintException(f.ctx, parcel.ID, blank), domain.CodeInvalid)
				requireNoError(t, f.logistics.ReprintException(f.ctx, parcel.ID, incident))
				requireCode(t, f.logistics.ReprintException(f.ctx, parcel.ID, incident), domain.CodeConflict)
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: parcel.ID, Description: incident.Reason}), 1)
				if len(f.remote.shipments) != 2 || read().Status != string(domain.ReprintException) {
					t.Fatal("rebooking was not explicit")
				}
				// The already submitted request and a different order's shipment cannot start a new round.
				_, err = f.logistics.Create(f.ctx, order.ID, in)
				requireCode(t, err, domain.CodeConflict)
				in.PreviousShipmentID = original.ID
				_, err = f.logistics.Create(f.ctx, order.ID, in)
				requireCode(t, err, domain.CodeConflict)
				if len(f.remote.shipments) != 2 {
					t.Fatal("stale rebooking reached SF")
				}
				in.PreviousShipmentID = parcel.ID
				retired := read()
				incident.Version = &retired.Version
				requireCode(t, f.logistics.ReprintException(f.ctx, retired.ID, incident), domain.CodeConflict)
				incident.Action = logistics.CloseClaim
				incident.Reason = "客户确认已无需重寄"
				next := retired
				if scenario == "rebook-and-close" {
					next, err = f.logistics.Create(f.ctx, order.ID, in)
					requireNoError(t, err)
					if next.ID == parcel.ID || next.RequestNo == parcel.RequestNo || len(f.remote.shipments) != 3 {
						t.Fatal("invalid new booking")
					}
					requireCode(t, f.logistics.ReprintException(f.ctx, retired.ID, incident), domain.CodeConflict)
					stale := in
					stale.PreviousShipmentID = 0
					_, err = f.logistics.Create(f.ctx, order.ID, stale)
					requireCode(t, err, domain.CodeConflict)
					requireNoError(t, f.logistics.Apply(f.ctx, routeResult(parcel, domain.Delivered, at)))
					assertRows(t, dao.ServiceTicket.Ctx(f.ctx).Where(do.ServiceTicket{Id: ticketID, AfterSaleState: domain.AfterSaleReady}), 1)
					requireNoError(t, f.logistics.Apply(f.ctx, routeResult(next, domain.PickedUp, at)))
					next = read()
					incident.Version = &next.Version
				}
				requireNoError(t, f.logistics.ReprintException(f.ctx, next.ID, incident))
				requireCode(t, f.logistics.ReprintException(f.ctx, next.ID, incident), domain.CodeConflict)
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: next.ID, Description: incident.Reason}), 1)
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: retired.ID, Description: "仅平台可见的核查单号"}), 1)
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(next, domain.Delivered, at)))
				claim, err := cases.CustomerTicket(f.ctx, ticketID)
				requireNoError(t, err)
				if claim.Ticket.AfterSaleState != domain.AfterSaleStopped || claim.Ticket.ClosedAt == 0 || claim.Ticket.Resolution != "同意按原规格补印" {
					t.Fatal("incorrect incident projection")
				}
				shown, err := f.logistics.GetForTicket(f.ctx, order.ID, ticketID, ordering.Customer)
				requireNoError(t, err)
				if shown.Shipment.DeliveredAt != 0 || shown.Shipment.LastError != "" || shown.Shipment.Status != string(domain.ReprintException) {
					t.Fatal("customer sees a private note or a false signature")
				}
				_, err = f.logistics.Create(f.ctx, order.ID, in)
				requireCode(t, err, domain.CodeConflict)
				if current := f.order(t, order.ID); current.Version != order.Version || current.DeliveredAt != order.DeliveredAt || current.CommissionAmountFen != order.CommissionAmountFen {
					t.Fatal("commercial order changed")
				}
			})
		})
	}
}
