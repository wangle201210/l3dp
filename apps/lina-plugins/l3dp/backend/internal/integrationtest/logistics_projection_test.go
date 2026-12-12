// This file verifies platform diagnostics stay out of customer and merchant logistics JSON without deleting persisted evidence.

package integrationtest

import (
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"strings"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// TestShipmentDiagnosticsArePlatformOnly covers all three authorized surfaces and uniform rejection outside the owned order.
func TestShipmentDiagnosticsArePlatformOnly(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o := sfPendingShipmentOrder(t, f, "shipment-diagnostic")
		shipment, err := f.logistics.Create(f.ctx, o.ID, logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"打印模型"}`), PickupStart: time.Now().UTC().Add(time.Hour).UnixMilli()})
		requireNoError(t, err)
		const diagnostic = "internal provider reference: fixture-configuration"
		_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: shipment.ID}).Data(do.Shipment{LastError: diagnostic}).Update()
		requireNoError(t, err)
		for _, view := range []ordering.View{ordering.Platform, ordering.Customer, ordering.Merchant} {
			out, err := f.logistics.Get(f.ctx, o.ID, view)
			requireNoError(t, err)
			encoded, err := json.Marshal(out)
			requireNoError(t, err)
			if view == ordering.Platform {
				if out.Shipment.LastError != diagnostic || !strings.Contains(string(encoded), diagnostic) {
					t.Fatalf("platform lost persisted diagnostic: %s", encoded)
				}
			} else if out.Shipment.LastError != "" || strings.Contains(string(encoded), "lastError") || strings.Contains(string(encoded), diagnostic) {
				t.Fatalf("%s received platform-only diagnostics: %s", view, encoded)
			}
			if out.Shipment.TrackingNo != shipment.TrackingNo || out.Shipment.Status != shipment.Status {
				t.Fatalf("safe projection changed carrier facts: %+v", out)
			}
		}
		var stored *entity.Shipment
		requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: shipment.ID}).Scan(&stored))
		if stored.LastError != diagnostic {
			t.Fatal("customer projection changed diagnostic evidence")
		}
		otherOrders, err := ordering.New(f.other, f.quotes, orderactivity.New(), f.payments, ordering.Config{})
		requireNoError(t, err)
		otherLogistics, err := logistics.New(f.other, otherOrders, f.remote)
		requireNoError(t, err)
		if _, err := otherLogistics.Get(f.ctx, o.ID, ordering.Customer); err == nil {
			t.Fatal("another customer read shipment facts")
		}
		if _, err := otherLogistics.Get(f.ctx, o.ID, ordering.Merchant); err == nil {
			t.Fatal("another merchant read shipment facts")
		}
	})
}
