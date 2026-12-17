// These rollback-only tests exercise the purchased SF product across booking, cancellation and recovery.
package integrationtest

import (
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
)

// TestSFCheckoutProduct verifies both omission and explicit submission against the locked commercial snapshot.
func TestSFCheckoutProduct(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order := sfPendingShipmentOrder(t, f, "checkout-product")
		in := logistics.Request{Product: "2", Package: []byte(`{"weightKg":"0.31","parcelQty":1,"cargoName":"打印模型"}`), PickupStart: time.Now().Add(time.Hour).UnixMilli()}
		for _, snapshot := range []string{`{"shippingProduct":null}`, `{"shippingProduct":"99"}`, `{"shippingProduct":1}`} {
			_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PricingSnapshot: snapshot}).Update()
			requireNoError(t, err)
			_, err = f.logistics.Create(f.ctx, order.ID, in)
			requireCode(t, err, domain.CodeInvalid)
		}
		_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{PricingSnapshot: `{"shippingProduct":"1","expedited":false}`}).Update()
		requireNoError(t, err)
		_, err = f.logistics.Create(f.ctx, order.ID, in)
		requireCode(t, err, domain.CodeConflict)
		assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: order.ID}), 0)
		if len(f.remote.shipments) != 0 {
			t.Fatal("conflicting selection reached SF")
		}
		in.Product = ""
		first, err := f.logistics.Create(f.ctx, order.ID, in)
		requireNoError(t, err)
		if first.Product != "1" || len(f.remote.shipments) != 1 || f.remote.shipments[0].Product != "1" {
			t.Fatal("missing product did not resolve to purchased express")
		}
		in.Product = "2"
		_, err = f.logistics.Create(f.ctx, order.ID, in)
		requireCode(t, err, domain.CodeConflict)
		cancellation, err := logistics.New(f.actor, f.orders, &dispatchCarrier{onCancel: func() {}})
		requireNoError(t, err)
		requireNoError(t, cancellation.Cancel(f.ctx, first.ID))
		_, err = f.logistics.Create(f.ctx, order.ID, in)
		requireCode(t, err, domain.CodeConflict)
		in.Product = "1"
		second, err := f.logistics.Create(f.ctx, order.ID, in)
		requireNoError(t, err)
		if first.ID == second.ID || len(f.remote.shipments) != 2 || f.remote.shipments[1].Product != "1" {
			t.Fatal("rebooking lost original selection")
		}
	})
}

// TestSFCheckoutProductRecovery fails closed if a persisted booking differs from checkout during retry.
func TestSFCheckoutProductRecovery(t *testing.T) {
	for _, product := range []string{"1", "2"} {
		t.Run(product, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				row := makeUndispatchedShipment(t, f, domain.Unknown)
				_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: row.OrderId}).Data(do.Order{PricingSnapshot: `{"shippingProduct":"` + product + `","expedited":true}`}).Update()
				requireNoError(t, err)
				remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Failed)}}
				worker, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				_, err = worker.Retry(f.ctx, row.Id)
				if product != row.CarrierProduct {
					requireCode(t, err, domain.CodeConflict)
					if len(remote.created) != 0 {
						t.Fatal("mismatched booking was sent")
					}
					return
				}
				requireNoError(t, err)
				if len(remote.created) != 1 || remote.created[0].Product != product || remote.created[0].Number != row.RequestNo {
					t.Fatal("retry changed product or number")
				}
			})
		})
	}
}
