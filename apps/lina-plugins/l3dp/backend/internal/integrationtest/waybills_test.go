// This file checks verified-waybill correlation against real PostgreSQL indexes without changing commercial state.

package integrationtest

import (
	"encoding/json"
	"testing"
	"time"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/logistics"
)

// TestWaybillResolutionRejectsUnknownAndAmbiguousOwners keeps the callback exception restricted to one precise local carrier identity.
func TestWaybillResolutionRejectsUnknownAndAmbiguousOwners(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o := sfPendingShipmentOrder(t, f, "waybill-owner")
		request := logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"PDF回调验证"}`), PickupStart: time.Now().Add(time.Hour).UnixMilli()}
		shipment, err := f.logistics.Create(f.ctx, o.ID, request)
		requireNoError(t, err)
		before := f.order(t, o.ID)
		id, err := f.logistics.ResolveWaybill(f.ctx, shipment.TrackingNo)
		requireNoError(t, err)
		if id != shipment.ID {
			t.Fatal("verified waybill did not resolve its local shipment")
		}
		_, err = f.logistics.ResolveWaybill(f.ctx, "SF-NOT-LOCAL")
		requireCode(t, err, domain.CodeNotFound)
		_, err = f.logistics.ResolveWaybill(f.ctx, " "+shipment.TrackingNo)
		requireCode(t, err, domain.CodeInvalid)
		other := sfPendingShipmentOrder(t, f, "waybill-ambiguous")
		second, err := f.logistics.Create(f.ctx, other.ID, request)
		requireNoError(t, err)
		_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: second.ID}).Data(do.Shipment{TrackingNo: shipment.TrackingNo}).Update()
		requireNoError(t, err)
		_, err = f.logistics.ResolveWaybill(f.ctx, shipment.TrackingNo)
		requireCode(t, err, domain.CodeConflict)
		after := f.order(t, o.ID)
		if after.Status != before.Status || after.Version != before.Version || after.CompletedAt != 0 || after.DeliveredAt != 0 {
			t.Fatal("waybill correlation changed commercial or delivery facts")
		}
		assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: shipment.ID}), 0)
	})
}
