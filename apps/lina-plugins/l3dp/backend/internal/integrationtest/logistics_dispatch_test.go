// These rollback-only tests interleave SF calls from independent service instances at the network boundary.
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
	"lina-plugin-l3dp/backend/internal/service/logistics"
)

// dispatchCarrier models temporary order absence while SF accepts a create request.
type dispatchCarrier struct {
	integration.Service
	queries, creates  int
	onQuery, onCreate func()
	timeout           bool
	onCancel          func()
	screening         bool
	waitForDeadline   bool
}

func (r *dispatchCarrier) QueryShipment(_ context.Context, number string) (integration.ShipmentResult, error) {
	r.queries++
	if r.queries == 1 && r.onQuery != nil {
		r.onQuery()
	}
	if r.queries == 1 && r.onCancel != nil {
		if r.screening {
			return integration.ShipmentResult{Number: number, CarrierOrderNo: number, State: string(domain.Waiting)}, nil
		}
		return integration.ShipmentResult{Number: number, State: string(domain.Ordered), TrackingNo: "SF-" + number}, nil
	}
	return integration.ShipmentResult{Number: number, State: string(domain.Failed)}, nil
}

func (r *dispatchCarrier) CancelShipment(_ context.Context, number string) (integration.ShipmentResult, error) {
	r.onCancel()
	if r.screening {
		return integration.ShipmentResult{Number: number, State: string(domain.Cancelled)}, nil
	}
	return integration.ShipmentResult{}, domain.Unavailable(context.DeadlineExceeded)
}

func (r *dispatchCarrier) CreateShipment(ctx context.Context, in integration.ShipmentRequest) (integration.ShipmentResult, error) {
	r.creates++
	if r.creates == 1 && r.onCreate != nil {
		r.onCreate()
	}
	if r.waitForDeadline {
		<-ctx.Done()
		return integration.ShipmentResult{}, domain.Unavailable(ctx.Err())
	}
	if r.timeout {
		return integration.ShipmentResult{}, domain.Unavailable(context.DeadlineExceeded)
	}
	return integration.ShipmentResult{Number: in.Number, State: string(domain.Ordered), TrackingNo: "SF-" + in.Number}, nil
}

// TestSFDispatchGuard protects against a concurrent cancellation and a stale absence query arriving after acceptance.
func TestSFDispatchGuard(t *testing.T) {
	for _, scenario := range []string{"cancel-during-dispatch", "stale-absence", "timeout", "cancel-timeout"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				row := makeUndispatchedShipment(t, f, domain.Unknown)
				remote := &dispatchCarrier{}
				first, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				second, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				request := logistics.Request{Product: row.CarrierProduct, Package: []byte(row.PackageSnapshot), PickupStart: row.PickupStartAt.UnixMilli()}
				switch scenario {
				case "cancel-during-dispatch":
					remote.onCreate = func() {
						requireCode(t, second.Cancel(f.ctx, row.Id), domain.CodeConflict)
						_, err := second.Retry(f.ctx, row.Id)
						requireCode(t, err, domain.CodeConflict)
						_, err = second.Create(f.ctx, row.OrderId, request)
						requireCode(t, err, domain.CodeConflict)
					}
					_, err = first.Retry(f.ctx, row.Id)
					requireNoError(t, err)
				case "stale-absence":
					remote.onQuery = func() {
						_, err := second.Retry(f.ctx, row.Id)
						requireNoError(t, err)
					}
					requireCode(t, first.Cancel(f.ctx, row.Id), domain.CodeConflict)
				case "cancel-timeout":
					remote.onCancel = func() {
						_, err := second.Retry(f.ctx, row.Id)
						requireCode(t, err, domain.CodeConflict)
					}
					requireCode(t, first.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
					if remote.creates != 0 {
						t.Fatal("a second shipment was dispatched while cancellation was still uncertain")
					}
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Ordered, TrackingNo: "SF-" + row.RequestNo}), 1)
					return
				case "timeout":
					remote.timeout = true
					_, err = first.Retry(f.ctx, row.Id)
					requireCode(t, err, domain.CodeUnavailable)
					requireCode(t, second.Cancel(f.ctx, row.Id), domain.CodeConflict)
					past := time.Now().UTC().Add(-2 * time.Minute)
					_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
					requireNoError(t, err)
					requireNoError(t, second.Cancel(f.ctx, row.Id))
					remote.timeout = false
					next, err := second.Create(f.ctx, row.OrderId, request)
					requireNoError(t, err)
					if next.RequestNo == row.RequestNo || next.Status != string(domain.Ordered) || remote.queries != 2 {
						t.Fatalf("confirmed absence did not allow an explicit new attempt: %+v", next)
					}
					return
				}
				// A contradictory absence after SF assigned a waybill cannot release the active request either.
				requireCode(t, second.Cancel(f.ctx, row.Id), domain.CodeConflict)
				_, err = second.Retry(f.ctx, row.Id)
				requireCode(t, err, domain.CodeConflict)
				if remote.creates != 1 {
					t.Fatalf("carrier received %d creations", remote.creates)
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: row.OrderId, RequestNo: row.RequestNo, Status: domain.Ordered, TrackingNo: "SF-" + row.RequestNo}), 1)
			})
		})
	}
}

// TestSFScreeningCancellation protects a cancellation before SF has assigned any waybill.
func TestSFScreeningCancellation(t *testing.T) {
	for _, scenario := range []string{"in-flight", "late-result"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				row := makeUndispatchedShipment(t, f, domain.Unknown)
				past := time.Now().UTC().Add(-2 * time.Minute)
				_, err := dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
				requireNoError(t, err)
				remote := &dispatchCarrier{screening: true}
				first, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				second, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				remote.onCancel = func() {
					if scenario == "late-result" {
						// A newer authenticated observation must survive the older cancellation reply.
						requireNoError(t, second.Apply(f.ctx, integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Ordered), TrackingNo: "SF-" + row.RequestNo}))
						return
					}
					_, err := second.Retry(f.ctx, row.Id)
					requireCode(t, err, domain.CodeConflict)
					requireCode(t, second.Cancel(f.ctx, row.Id), domain.CodeConflict)
				}
				err = first.Cancel(f.ctx, row.Id)
				if scenario == "late-result" {
					requireCode(t, err, domain.CodeConflict)
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Ordered, TrackingNo: "SF-" + row.RequestNo}), 1)
				} else {
					requireNoError(t, err)
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Cancelled}), 1)
				}
				if remote.queries != 1 || remote.creates != 0 {
					t.Fatalf("cancellation raced with %d queries and %d creations", remote.queries, remote.creates)
				}
			})
		})
	}
}

// TestSFRecoveryDispatchFailure verifies the retry timer and operator diagnostic on a failed original-key resend.
func TestSFRecoveryDispatchFailure(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		row := makeUndispatchedShipment(t, f, domain.Unknown)
		isolateRecoveryQueues(t, f, row.OrderId, row.Id)
		var claimed entity.Shipment
		remote := &dispatchCarrier{waitForDeadline: true}
		remote.onCreate = func() {
			requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Scan(&claimed))
		}
		svc, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		ctx, cancel := context.WithTimeout(f.ctx, 2*time.Second)
		defer cancel()
		requireCode(t, svc.ProcessPending(ctx, 10), domain.CodeUnavailable)
		var saved *entity.Shipment
		requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Scan(&saved))
		if saved == nil || saved.Status != string(domain.Unknown) || saved.LastError == "" || saved.NextActionAt == nil || saved.LastAttemptAt == nil ||
			claimed.LastAttemptAt == nil || !saved.LastAttemptAt.Equal(*claimed.LastAttemptAt) ||
			saved.NextActionAt.Before(saved.LastAttemptAt.Add(5*time.Minute)) || saved.NextActionAt.After(time.Now().Add(5*time.Minute)) {
			t.Fatalf("resend failure lost its diagnostic or backoff: %+v", saved)
		}
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeConflict)
		if remote.queries != 1 || remote.creates != 1 {
			t.Fatalf("unexpected repeat after resend failure: queries=%d creates=%d", remote.queries, remote.creates)
		}
		// Manual reconciliation may proceed after the original lease, ahead of the worker timer.
		past := time.Now().UTC().Add(-2 * time.Minute)
		_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{LastAttemptAt: &past}).Update()
		requireNoError(t, err)
		requireNoError(t, svc.Cancel(f.ctx, row.Id))
	})
}

// TestSFLocalFixtures never submits or looks up demo requests, including from the recovery queue.
func TestSFLocalFixtures(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		row := makeUndispatchedShipment(t, f, domain.Unknown)
		isolateRecoveryQueues(t, f, row.OrderId, row.Id)
		_, err := dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{RequestNo: "DEMO_SHIPMENT_" + row.RequestNo}).Update()
		requireNoError(t, err)
		remote := &dispatchCarrier{}
		svc, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		_, err = svc.Retry(f.ctx, row.Id)
		requireCode(t, err, domain.CodeConflict)
		requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeConflict)
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		other := sfPendingShipmentOrder(t, f, "local-only")
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: other.ID}).Data(do.Order{OrderNo: "L3DP_DEMO_ORDER_120"}).Update()
		requireNoError(t, err)
		_, err = svc.Create(f.ctx, other.ID, logistics.Request{Product: row.CarrierProduct, Package: []byte(row.PackageSnapshot), PickupStart: row.PickupStartAt.UnixMilli()})
		requireCode(t, err, domain.CodeConflict)
		assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: other.ID}), 0)
		if remote.queries != 0 || remote.creates != 0 {
			t.Fatal("demo shipment reached SF")
		}
	})
}
