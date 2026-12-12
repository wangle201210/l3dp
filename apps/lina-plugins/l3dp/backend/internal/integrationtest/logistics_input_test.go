// This file verifies pickup scheduling inputs are rejected before active shipment rows or remote requests exist.

package integrationtest

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	logisticsv1 "lina-plugin-l3dp/backend/api/logistics/v1"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/logistics"
)

// TestPickupStartRequiredBeforePersistence covers typed API validation and direct service calls on a real shippable order.
func TestPickupStartRequiredBeforePersistence(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o := sfPendingShipmentOrder(t, f, "required-pickup")
		in := logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"打印模型"}`)}
		for _, start := range []int64{0, -1} {
			in.PickupStart = start
			if err := g.Validator().Data(logisticsv1.CreateReq{ID: o.ID, Request: in}).Run(f.ctx); err == nil {
				t.Fatalf("typed create accepted missing/nonpositive pickup time: %d", start)
			}
			_, err := f.logistics.Create(f.ctx, o.ID, in)
			requireCode(t, err, domain.CodeInvalid)
			assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: o.ID}), 0)
			if len(f.remote.shipments) != 0 {
				t.Fatal("invalid scheduling created an external shipment")
			}
		}
		in.PickupStart = time.Now().UTC().Add(time.Hour).UnixMilli()
		created, err := f.logistics.Create(f.ctx, o.ID, in)
		requireNoError(t, err)
		if created.Status != string(domain.Ordered) || len(f.remote.shipments) != 1 || !f.remote.shipments[0].PickupEnd.IsZero() {
			t.Fatalf("valid pickup with optional end did not recover directly: %+v", created)
		}
	})
}

// TestSFRejectsInvalidFrozenAddresses also protects orders created before address validation was introduced.
func TestSFRejectsInvalidFrozenAddresses(t *testing.T) {
	for _, invalid := range []string{"sender", "receiver"} {
		t.Run(invalid, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				order := sfPendingShipmentOrder(t, f, "invalid-"+invalid)
				if invalid == "sender" {
					_, err := dao.Factory.Ctx(f.ctx).Where(do.Factory{Id: f.factoryID}).Data(do.Factory{City: ""}).Update()
					requireNoError(t, err)
				} else {
					_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: order.ID}).Data(do.Order{ReceiverSnapshot: `{"name":"receiver","phone":"13800000001","province":"广东省","address":"street"}`}).Update()
					requireNoError(t, err)
				}
				_, err := f.logistics.Create(f.ctx, order.ID, logistics.Request{
					Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"打印模型"}`),
					PickupStart: time.Now().Add(time.Hour).UnixMilli(),
				})
				requireCode(t, err, domain.CodeInvalid)
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: order.ID}), 0)
				if len(f.remote.shipments) != 0 {
					t.Fatal("invalid contact reached carrier")
				}
			})
		})
	}
}
