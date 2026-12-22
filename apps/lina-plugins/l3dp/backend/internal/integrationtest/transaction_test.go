// This file verifies commercial state, ownership, exact quote confirmation and weekly reservation across real PostgreSQL transactions.
// External signatures/geometry have separate protocol/parser tests; these scenarios substitute only their already-verified projections.

package integrationtest

import (
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"strings"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/catalog"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// TestAssignmentHistory records each change atomically while keeping internal coordination out of public timelines.
func TestAssignmentHistory(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, _, _ := f.placeAndPay(t, "assignment-history")
		requireNoError(t, f.orders.Review(f.ctx, o.ID, o.Version, true, "可生产"))
		o = f.order(t, o.ID)
		otherID, err := dao.Factory.Ctx(f.ctx).Data(do.Factory{Code: f.code + "B", Name: "工厂乙", ContactName: "factoryB", ContactPhone: "13900000002", Province: "广东省", City: "深圳市", District: "宝安区", Address: "工厂地址3号"}).InsertAndGetId()
		requireNoError(t, err)
		requireNoError(t, f.orders.Assign(f.ctx, o.ID, o.Version, f.factoryID, ""))
		requireCode(t, f.orders.Assign(f.ctx, o.ID, o.Version, otherID, "过期记录"), domain.CodeConflict)
		o = f.order(t, o.ID)
		requireNoError(t, f.orders.Assign(f.ctx, o.ID, o.Version, otherID, "内部改派说明"))
		var history []entity.OrderEvent
		requireNoError(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventAssigned}).OrderAsc("id").Scan(&history))
		if len(history) != 2 || history[1].Note != "内部改派说明" || f.order(t, o.ID).FactoryID != otherID {
			t.Fatalf("unexpected assignment history: %+v", history)
		}
		for i, pair := range [][2]int64{{0, f.factoryID}, {f.factoryID, otherID}} {
			var detail map[string]int64
			requireNoError(t, json.Unmarshal([]byte(history[i].Detail), &detail))
			if len(detail) != 2 || detail["fromFactoryId"] != pair[0] || detail["toFactoryId"] != pair[1] {
				t.Fatalf("assignment %d has lost the original or new factory: %+v", i, detail)
			}
		}
		for _, view := range []ordering.View{ordering.Customer, ordering.Merchant} {
			detail, err := f.orders.Get(f.ctx, o.ID, view)
			requireNoError(t, err)
			raw, err := json.Marshal(detail.Events)
			requireNoError(t, err)
			for _, private := range []string{"fromFactoryId", "toFactoryId", "内部改派说明"} {
				if strings.Contains(string(raw), private) {
					t.Fatalf("assignment detail leaked to %s", view)
				}
			}
		}
	})
}

// TestCommercialLifecycle reaches settlement only after payment, approved review, production, real route delivery and explicit confirmation.
func TestCommercialLifecycle(t *testing.T) {
	for _, confirmer := range []ordering.View{ordering.Customer, ordering.Platform} {
		t.Run(string(confirmer), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, p, paid := f.placeAndPay(t, "full-lifecycle")
				requireNoError(t, f.orders.Review(f.ctx, o.ID, o.Version, true, "可打印"))
				o = f.order(t, o.ID)
				if o.Status != string(domain.PendingProduction) || o.ReviewStatus != string(domain.ReviewApproved) {
					t.Fatalf("paid review did not approve: %+v", o)
				}
				requireCode(t, f.orders.RequestRefund(f.ctx, o.ID, "通过后尝试退款"), domain.CodeConflict)
				assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}), 0)
				// Replayed and delayed payment notifications must not reset an approved order to pending_review.
				requireNoError(t, f.payments.ApplyPayment(f.ctx, paid))
				requireNoError(t, f.payments.ApplyPayment(f.ctx, integration.PaymentResult{Number: p.Number, State: string(domain.Waiting), AmountFen: p.AmountFen}))
				afterReplay := f.order(t, o.ID)
				if afterReplay.Status != o.Status || afterReplay.Version != o.Version {
					t.Fatalf("late payment callback regressed the order: before=%+v after=%+v", o, afterReplay)
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: "paid"}), 1)
				contradictory := paid
				contradictory.TransactionID = "another-provider-payment"
				requireCode(t, f.payments.ApplyPayment(f.ctx, contradictory), domain.CodeConflict)
				requireNoError(t, f.orders.Assign(f.ctx, o.ID, o.Version, f.factoryID, "安排工厂"))
				o = f.order(t, o.ID)
				requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.Producing)))
				o = f.order(t, o.ID)
				if o.FactoryID != f.factoryID || o.Status != string(domain.Producing) || o.ProductionStartedAt == 0 {
					t.Fatalf("production did not preserve its assigned factory: %+v", o)
				}
				requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.PendingShipment)))
				o = f.order(t, o.ID)
				requireCode(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer), domain.CodeConflict)
				start := time.Now().UTC().Add(time.Hour)
				shipment, err := f.logistics.Create(f.ctx, o.ID, logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"3D打印制品"}`), PickupStart: start.UnixMilli(), PickupEnd: start.Add(time.Hour).UnixMilli()})
				requireNoError(t, err)
				if shipment.Status != string(domain.Ordered) || shipment.TrackingNo == "" || len(f.remote.shipments) != 1 {
					t.Fatalf("platform did not obtain a provider waybill: %+v", shipment)
				}
				request := f.remote.shipments[0]
				var sender, receiver struct {
					Name string `json:"name"`
				}
				requireNoError(t, json.Unmarshal(request.Sender, &sender))
				requireNoError(t, json.Unmarshal(request.Receiver, &receiver))
				if sender.Name != "factory" || receiver.Name != "owner" || request.Number != shipment.RequestNo || request.PickupStart.IsZero() {
					t.Fatalf("shipment contacts were not taken from immutable platform snapshots: %+v", request)
				}
				requireNoError(t, f.logistics.Apply(f.ctx, routeResult(shipment, domain.PickedUp, time.Now().UTC())))
				o = f.order(t, o.ID)
				if o.Status != string(domain.Shipped) || o.DeliveredAt != 0 {
					t.Fatalf("pickup implied delivery or failed to ship: %+v", o)
				}
				requireCode(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer), domain.CodeConflict)
				delivery := routeResult(shipment, domain.Delivered, time.Now().UTC())
				requireNoError(t, f.logistics.Apply(f.ctx, delivery))
				requireNoError(t, f.logistics.Apply(f.ctx, delivery))
				o = f.order(t, o.ID)
				if o.Status != string(domain.Shipped) || o.DeliveredAt == 0 || o.CompletedAt != 0 {
					t.Fatalf("carrier signature must wait for explicit completion: %+v", o)
				}
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: shipment.ID}), 2)
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: "delivered"}), 1)
				if v := activityVersion(t, f.ctx, o.ID); v != 2 {
					t.Fatalf("platform/system activity leaked: %d", v)
				}
				requireNoError(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer))
				requireNoError(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer))
				expectedActivity := int64(2)
				if confirmer == ordering.Customer {
					expectedActivity++
				}
				if v := activityVersion(t, f.ctx, o.ID); v != expectedActivity {
					t.Fatalf("completion activity=%d expected=%d", v, expectedActivity)
				}
				o = f.order(t, o.ID)
				if o.Status != string(domain.Completed) || o.CompletedAt == 0 {
					t.Fatalf("explicit completion did not finish the order: %+v", o)
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: "completed"}), 1)
				settleCompletedOrder(t, f, o.ID)
			})
		})
	}
}

// settleCompletedOrder gives the already-completed order a historical business timestamp because public constructors have no test clock.
// It preserves every real transition above, changes no automatic audit field, and exercises two closed periods without wall-clock waiting.
func settleCompletedOrder(t *testing.T, f *transactionFixture, orderID int64) {
	t.Helper()
	zone, err := time.LoadLocation("Asia/Shanghai")
	requireNoError(t, err)
	local := time.Now().In(zone)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	firstStart := monday.AddDate(0, 0, -14)
	historicalCompletion := monday.AddDate(0, 0, -8).UTC()
	historicalDelivery := historicalCompletion.Add(-domain.AfterSaleWindow)
	_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: orderID, Status: domain.Completed}).Data(do.Order{DeliveredAt: &historicalDelivery, CompletedAt: &historicalCompletion}).Update()
	requireNoError(t, err)
	// Later merchant pricing changes cannot rewrite the order's frozen 10% commission.
	_, err = dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: f.actor.shop}).Data(do.Shop{CommissionRateBps: 2000, Status: domain.Disabled}).Update()
	requireNoError(t, err)
	first, err := f.finance.Generate(f.ctx, f.actor.shop, firstStart.Format(time.DateOnly))
	requireNoError(t, err)
	if first.OrderCount != 1 || first.PaidGoodsFen != 2500 || first.CommissionFen != 250 || first.Status != string(domain.Generated) || first.PaidAt != 0 {
		t.Fatalf("settlement used freight/current rate or implied payout: %+v", first)
	}
	again, err := f.finance.Generate(f.ctx, f.actor.shop, firstStart.Format(time.DateOnly))
	requireNoError(t, err)
	if again.ID != first.ID || again.OrderCount != 1 {
		t.Fatalf("same week generated duplicate statements: %+v / %+v", first, again)
	}
	second, err := f.finance.Generate(f.ctx, f.actor.shop, monday.AddDate(0, 0, -7).Format(time.DateOnly))
	requireNoError(t, err)
	if second.OrderCount != 0 || second.CommissionFen != 0 {
		t.Fatalf("same order settled a second time in another week: %+v", second)
	}
	assertRows(t, dao.SettlementItem.Ctx(f.ctx).Where(do.SettlementItem{OrderId: orderID}), 1)
}

// TestQuoteAndIdempotencyGuards refuses changed line prices even when their total is unchanged and converges exact replays.
func TestQuoteAndIdempotencyGuards(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		input := f.selection("confirmed-quote")
		for i, id := range f.models {
			_, err := dao.Model.Ctx(f.ctx).Where(do.Model{Id: id}).Data(do.Model{SourceFilename: []string{"左侧板.stl", "右侧板.stl"}[i]}).Update()
			requireNoError(t, err)
		}
		f.quotes.prices[f.models[0]] = 1100
		f.quotes.prices[f.models[1]] = 300
		_, err := f.orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeConflict)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		f.quotes.prices[f.models[0]] = 1000
		f.quotes.prices[f.models[1]] = 500
		order, err := f.orders.Place(f.ctx, input)
		requireNoError(t, err)
		second, err := f.orders.Place(f.ctx, input)
		requireNoError(t, err)
		if second.ID != order.ID {
			t.Fatal("exact replay allocated another commercial order")
		}
		assertRows(t, dao.OrderItem.Ctx(f.ctx).Where(do.OrderItem{OrderId: order.ID}), 2)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 1)
		changed := input
		changed.Remark = "different requested terms"
		_, err = f.orders.Place(f.ctx, changed)
		requireCode(t, err, domain.CodeConflict)
		// Mutating the live quote after an exact replay cannot rewrite persisted terms or immutable line JSON.
		f.quotes.prices[f.models[0]] = 2000
		second, err = f.orders.Place(f.ctx, input)
		requireNoError(t, err)
		if second.GoodsAmountFen != 2500 || second.TotalAmountFen != 2700 {
			t.Fatalf("live catalog changed the prior order: %+v", second)
		}
		detail, err := f.orders.Get(f.ctx, order.ID, ordering.Customer)
		requireNoError(t, err)
		if len(detail.Items) != 2 || detail.Items[0].UnitAmountFen != 1000 || !json.Valid(detail.Items[0].Material) || !json.Valid(detail.Items[0].PrintSpec) {
			t.Fatalf("commercial snapshots not preserved: %+v", detail.Items)
		}
		if detail.Items[0].ModelFilename != "左侧板.stl" || detail.Items[1].ModelFilename != "右侧板.stl" {
			t.Fatal("same-material lines lost the original filenames")
		}
		merchant, err := f.orders.Get(f.ctx, order.ID, ordering.Merchant)
		requireNoError(t, err)
		if merchant.Items[0].ModelFilename != "" || merchant.Items[1].ModelFilename != "" {
			t.Fatal("customer filename exposed to merchant")
		}
	})
}

// TestDirectOrderAfterShopScan verifies that a late scan cannot grant the shop order access or commission.
func TestDirectOrderAfterShopScan(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		customers, err := catalog.New(f.other, transactionUsers{}, &qrFiles{})
		requireNoError(t, err)
		_, err = customers.RegisterCustomer(f.ctx)
		requireNoError(t, err)
		_, err = customers.BindShop(f.ctx, f.code)
		requireNoError(t, err)

		// Use this fixture's models and address under the direct customer's identity.
		_, err = dao.Model.Ctx(f.ctx).WhereIn("id", f.models).Data(do.Model{CustomerId: f.other.customer}).Update()
		requireNoError(t, err)
		orders, err := ordering.New(f.other, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		input := f.selection("direct-after-scan")
		input.AddressID, input.AddressDigest = f.otherAddressID, f.otherAddressDigest
		order, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		if order.CustomerID != f.other.customer || order.ShopID != 0 || order.CommissionRateBps != 0 {
			t.Fatalf("late scan changed direct order attribution: %+v", order)
		}
		_, err = f.orders.Get(f.ctx, order.ID, ordering.Merchant)
		requireCode(t, err, domain.CodeNotFound)
	})
}

// TestCustomerIsolation verifies the real order, address, payment and logistics paths conceal another customer's records.
func TestCustomerIsolation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("owned-order"))
		requireNoError(t, err)
		otherOrders, err := ordering.New(f.other, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		_, err = otherOrders.Get(f.ctx, order.ID, ordering.Customer)
		requireCode(t, err, domain.CodeNotFound)
		list, err := otherOrders.List(f.ctx, ordering.Query{Page: 1, PageSize: 20, ShopID: f.actor.shop}, ordering.Customer)
		requireNoError(t, err)
		if list.Total != 0 || len(list.Items) != 0 {
			t.Fatalf("cross-customer list exposed the owner's order: %+v", list)
		}
		_, err = otherOrders.Place(f.ctx, f.selection("another-customer-using-owner-address"))
		requireCode(t, err, ordering.CodeAddressChanged)
		ownerInput := f.selection("owner-using-other-address")
		ownerInput.AddressID = f.otherAddressID
		_, err = f.orders.Place(f.ctx, ownerInput)
		requireCode(t, err, ordering.CodeAddressChanged)
		otherPayments, err := payservice.New(f.other, f.remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		_, err = otherPayments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireCode(t, err, domain.CodeNotFound)
		if len(f.remote.payments) != 0 {
			t.Fatal("cross-customer create reached the provider")
		}
		payment, err := f.payments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		_, err = otherPayments.Get(f.ctx, payment.Number)
		requireCode(t, err, domain.CodeNotFound)
		requireCode(t, otherOrders.RequestRefund(f.ctx, order.ID, "cross customer"), domain.CodeNotFound)
		requireCode(t, otherOrders.Complete(f.ctx, order.ID, order.Version, ordering.Customer), domain.CodeNotFound)
		otherLogistics, err := logistics.New(f.other, otherOrders, f.remote)
		requireNoError(t, err)
		_, err = otherLogistics.Get(f.ctx, order.ID, ordering.Customer)
		requireCode(t, err, domain.CodeNotFound)
	})
}

// TestFullRefundBranches exercises both allowed qualification paths, original-payment correlation and terminal replay protection.
func TestFullRefundBranches(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		name := "before-review-cancel"
		if rejected {
			name = "review-rejected"
		}
		t.Run(name, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order, paid, original := f.placeAndPay(t, name)
				reason := strings.Repeat("原因较长", 250)
				if rejected {
					requireNoError(t, f.orders.Review(f.ctx, order.ID, order.Version, false, reason))
				} else {
					requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, reason))
					requireNoError(t, f.orders.RequestRefund(f.ctx, order.ID, "重复提交退款"))
				}
				order = f.order(t, order.ID)
				if order.Status != string(domain.Refunding) {
					t.Fatalf("qualified refund did not reserve refund state: %+v", order)
				}
				row := f.refundRow(t, order.ID)
				if row.AmountFen != paid.AmountFen || row.PaymentId != paid.ID || row.Reason != reason || (rejected && row.ReasonType != "review_rejected") {
					t.Fatalf("refund not tied to full successful payment: %+v", row)
				}
				assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: order.ID}), 1)
				// A repeated payment callback must not restore a refunding order to awaiting review.
				requireNoError(t, f.payments.ApplyPayment(f.ctx, original))
				if f.order(t, order.ID).Status != string(domain.Refunding) {
					t.Fatal("payment replay invalidated the refund")
				}
				result := integration.RefundResult{Number: row.RefundNo, PaymentNumber: paid.Number, State: string(domain.Success), RefundID: "wx-refund-" + row.RefundNo, AmountFen: 2700, RefundedAt: time.Now().UTC()}
				wrong := result
				wrong.AmountFen = 2500
				requireCode(t, f.payments.ApplyRefund(f.ctx, wrong), domain.CodeConflict)
				wrong = result
				wrong.PaymentNumber = "another-original-payment"
				requireCode(t, f.payments.ApplyRefund(f.ctx, wrong), domain.CodeConflict)
				requireNoError(t, f.payments.ApplyRefund(f.ctx, result))
				requireNoError(t, f.payments.ApplyRefund(f.ctx, result))
				result.State = string(domain.Processing)
				requireNoError(t, f.payments.ApplyRefund(f.ctx, result))
				if f.order(t, order.ID).Status != string(domain.Refunded) || f.refundRow(t, order.ID).Status != string(domain.Success) {
					t.Fatal("refund did not finish or regressed after delayed processing")
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: order.ID, EventType: "refunded"}), 1)
				var paymentRow *entity.Payment
				requireNoError(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: paid.ID}).Scan(&paymentRow))
				if paymentRow == nil || paymentRow.Status != string(domain.Success) {
					t.Fatal("refund rewrote the original successful payment history")
				}
				statement, err := f.finance.Generate(f.ctx, f.actor.shop, "")
				requireNoError(t, err)
				if statement.OrderCount != 0 || statement.CommissionFen != 0 {
					t.Fatalf("refunded transaction entered merchant settlement: %+v", statement)
				}
			})
		})
	}
}

// TestPaymentReviewQualification rejects unpaid review/refund and rejects wrong provider amounts before any commercial transition.
func TestPaymentReviewQualification(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o, err := f.orders.Place(f.ctx, f.selection("qualification"))
		requireNoError(t, err)
		requireCode(t, f.orders.Review(f.ctx, o.ID, o.Version, true, "unpaid"), domain.CodeConflict)
		requireCode(t, f.orders.RequestRefund(f.ctx, o.ID, "unpaid"), domain.CodeConflict)
		p, err := f.payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		wrong := integration.PaymentResult{Number: p.Number, State: string(domain.Success), TransactionID: "wx-payment", AmountFen: 2500, PaidAt: time.Now().UTC()}
		requireCode(t, f.payments.ApplyPayment(f.ctx, wrong), domain.CodeConflict)
		if actual := f.order(t, o.ID); actual.Status != string(domain.PendingPayment) || actual.PaidAmountFen != 0 || actual.Version != o.Version {
			t.Fatalf("wrong provider amount modified the order: %+v", actual)
		}
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: "paid"}), 0)
		assertRows(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: o.ID}), 0)
	})
}
