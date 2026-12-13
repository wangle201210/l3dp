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
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// dispatchCarrier models temporary order absence while SF accepts a create request.
type dispatchCarrier struct {
	integration.Service
	queries, creates  int
	onQuery, onCreate func()
	timeout           bool
	onCancel          func()
	cancelTimeout     bool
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
	if r.cancelTimeout {
		return integration.ShipmentResult{}, domain.Unavailable(context.DeadlineExceeded)
	}
	return integration.ShipmentResult{Number: number, State: string(domain.Cancelled)}, nil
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

// TestSFEditedReservation verifies that a timeout cannot silently send old terms after a changed submission.
func TestSFEditedReservation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		o := sfPendingShipmentOrder(t, f, "edited-reservation")
		start := time.Now().UTC().Add(time.Hour).UnixMilli()
		original := logistics.Request{Product: "1", Package: []byte(`{"weightKg":"1.250","parcelQty":1,"cargoName":"原件"}`), PickupStart: start, PickupEnd: start + time.Hour.Milliseconds()}
		offline := &dispatchCarrier{timeout: true}
		first, err := logistics.New(f.actor, f.orders, offline)
		requireNoError(t, err)
		_, err = first.Create(f.ctx, o.ID, original)
		requireCode(t, err, domain.CodeUnavailable)
		detail, err := first.Get(f.ctx, o.ID, ordering.Platform)
		requireNoError(t, err)
		row := detail.Shipment
		if offline.creates != 1 || row.Status != string(domain.Unknown) {
			t.Fatal("timeout must preserve the uncertain booking")
		}
		// Simulate lease expiry and a new worker querying a confirmed absence.
		past := time.Now().UTC().Add(-2 * time.Minute)
		_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.ID}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
		requireNoError(t, err)
		remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Failed)}}
		restarted, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		for _, edit := range []func(*logistics.Request){
			func(r *logistics.Request) { r.Product = "2" },
			func(r *logistics.Request) { r.PickupStart++ },
			func(r *logistics.Request) { r.PickupEnd = 0 },
			func(r *logistics.Request) {
				r.Package = []byte(`{"weightKg":"0.125","parcelQty":1,"cargoName":"原件"}`)
			},
			func(r *logistics.Request) {
				r.Package = []byte(`{"weightKg":"1.250","parcelQty":1,"cargoName":"不同物品"}`)
			},
		} {
			changed := original
			edit(&changed)
			_, err = restarted.Create(f.ctx, o.ID, changed)
			requireCode(t, err, domain.CodeConflict)
		}
		if len(remote.shipmentQueries) != 0 || len(remote.created) != 0 {
			t.Fatal("edited booking reached the carrier")
		}
		assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: o.ID, Version: row.Version, Status: domain.Unknown}), 1)
		same := original
		same.Package = []byte(`{"cargoName":"原件", "parcelQty":1, "weightKg":"1.25"}`)
		booked, err := restarted.Create(f.ctx, o.ID, same)
		requireNoError(t, err)
		if len(remote.shipmentQueries) != 1 || remote.shipmentQueries[0] != row.RequestNo || len(remote.created) != 1 ||
			remote.created[0].Number != row.RequestNo || booked.ID != row.ID || booked.Status != string(domain.Ordered) {
			t.Fatal("equivalent booking must recover the same request after confirming absence")
		}
	})
}

// TestSFDispatchGuard protects against a concurrent cancellation and a stale absence query arriving after acceptance.
func TestSFDispatchGuard(t *testing.T) {
	for _, scenario := range []string{"cancel-during-dispatch", "stale-absence", "timeout", "cancel-timeout", "handover-during-cancel"} {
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
					remote.cancelTimeout = true
					remote.onCancel = func() {
						_, err := second.Retry(f.ctx, row.Id)
						requireCode(t, err, domain.CodeConflict)
					}
					requireCode(t, first.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
					assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: row.Id, SourceEventKey: "cancel_requested"}), 1)
					if remote.creates != 0 {
						t.Fatal("a second shipment was dispatched while cancellation was still uncertain")
					}
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Ordered, TrackingNo: "SF-" + row.RequestNo}), 1)
					return
				case "handover-during-cancel":
					row.RequestNo = "DEMO_" + row.RequestNo
					_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{RequestNo: row.RequestNo}).Update()
					requireNoError(t, err)
					remote.onCancel = func() {
						requireCode(t, second.Handover(f.ctx, row.Id), domain.CodeConflict)
					}
					requireNoError(t, first.Cancel(f.ctx, row.Id))
					requireNoError(t, second.Cancel(f.ctx, row.Id))
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Cancelled}).WhereNull("handed_over_at"), 1)
					next, err := second.Create(f.ctx, row.OrderId, request)
					requireNoError(t, err)
					if remote.queries != 1 || remote.creates != 1 || next.RequestNo == row.RequestNo || next.Status != string(domain.Ordered) {
						t.Fatalf("confirmed cancellation did not release the original reservation: %+v", next)
					}
					requireNoError(t, second.Handover(f.ctx, next.ID))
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

// TestSFScreeningCancelTimeout resumes an unanswered cancellation from another instance after the lease expires.
func TestSFScreeningCancelTimeout(t *testing.T) {
	for _, scenario := range []string{"scheduler", "retry", "create", "carrier-progress"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				row := makeUndispatchedShipment(t, f, domain.Unknown)
				isolateRecoveryQueues(t, f, row.OrderId, row.Id)
				expire := func() {
					past := time.Now().UTC().Add(-2 * time.Minute)
					_, err := dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
					requireNoError(t, err)
				}
				expire()
				cancel := func() {
					carrier := &dispatchCarrier{screening: true, cancelTimeout: true, onCancel: func() {}}
					svc, err := logistics.New(f.actor, f.orders, carrier)
					requireNoError(t, err)
					requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Unknown}), 1)
					expire()
				}
				cancel()
				remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Failed)}}
				restarted, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				switch scenario {
				case "scheduler":
					requireNoError(t, restarted.ProcessPending(f.ctx, 10))
				case "retry":
					cancel()
					remote.shipment.State = string(domain.Waiting)
					pending, err := restarted.Retry(f.ctx, row.Id)
					requireNoError(t, err)
					if pending.Status != string(domain.Unknown) {
						t.Fatal("screening without confirmed absence released the active shipment")
					}
					expire()
					remote.shipment.State = string(domain.Failed)
					_, err = restarted.Retry(f.ctx, row.Id)
					requireNoError(t, err)
				case "create":
					_, err = restarted.Create(f.ctx, row.OrderId, logistics.Request{Product: row.CarrierProduct, Package: []byte(row.PackageSnapshot), PickupStart: row.PickupStartAt.UnixMilli()})
					requireNoError(t, err)
				case "carrier-progress":
					remote.shipment.State = string(domain.Ordered)
					remote.shipment.TrackingNo = "SF-" + row.RequestNo
					accepted, err := restarted.Retry(f.ctx, row.Id)
					requireNoError(t, err)
					remote.shipment = integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Failed)}
					_, err = restarted.Retry(f.ctx, row.Id)
					requireCode(t, err, domain.CodeConflict)
					for _, status := range []domain.Status{domain.PickedUp, domain.Delivered} {
						remote.shipment = routeResult(accepted, status, time.Now().UTC())
						observed, err := restarted.Retry(f.ctx, row.Id)
						requireNoError(t, err)
						if observed.Status != string(status) || observed.TrackingNo != accepted.TrackingNo {
							t.Fatalf("cancellation suppressed a verified carrier fact: %+v", observed)
						}
					}
					if len(remote.created) != 0 || f.order(t, row.OrderId).Status != string(domain.Shipped) {
						t.Fatal("a confirmed shipment was recreated or completed automatically")
					}
					return
				}
				if len(remote.created) != 0 || len(remote.shipmentQueries) == 0 {
					t.Fatalf("expected reconciliation only, got %d queries and %d creates", len(remote.shipmentQueries), len(remote.created))
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Cancelled}), 1)
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: row.Id}), 1)
				for _, view := range []ordering.View{ordering.Platform, ordering.Customer, ordering.Merchant} {
					detail, err := restarted.Get(f.ctx, row.OrderId, view)
					requireNoError(t, err)
					if len(detail.Events) != 0 || detail.Shipment.Status != string(domain.Cancelled) {
						t.Fatalf("cancellation leaked into carrier routes or was lost: %+v", detail)
					}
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

// TestSFNumberPrefixes verifies that commercial and carrier identifiers never select a special processing path.
func TestSFNumberPrefixes(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		row := makeUndispatchedShipment(t, f, domain.Unknown)
		isolateRecoveryQueues(t, f, row.OrderId, row.Id)
		number := "DEMO_SHIPMENT_" + row.RequestNo
		_, err := dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{RequestNo: number}).Update()
		requireNoError(t, err)
		remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: number, State: string(domain.Failed)}}
		svc, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		requireNoError(t, svc.ProcessPending(f.ctx, 10))
		if len(remote.shipmentQueries) != 1 || remote.shipmentQueries[0] != number || len(remote.created) != 1 || remote.created[0].Number != number {
			t.Fatal("recovery must query and resend the original request number")
		}
		retried, err := svc.Retry(f.ctx, row.Id)
		requireNoError(t, err)
		if retried.Status != string(domain.Ordered) || retried.RequestNo != number || len(remote.shipmentQueries) != 2 || len(remote.created) != 1 {
			t.Fatalf("manual retry did not reuse the accepted request: %+v", retried)
		}
		other := sfPendingShipmentOrder(t, f, "prefixed-order")
		orderNo, err := domain.Number("L3DP_DEMO_")
		requireNoError(t, err)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: other.ID}).Data(do.Order{OrderNo: orderNo}).Update()
		requireNoError(t, err)
		created, err := f.logistics.Create(f.ctx, other.ID, logistics.Request{Product: row.CarrierProduct, Package: []byte(row.PackageSnapshot), PickupStart: row.PickupStartAt.UnixMilli()})
		requireNoError(t, err)
		if created.Status != string(domain.Ordered) || len(f.remote.shipments) != 1 || f.remote.shipments[0].Number != created.RequestNo {
			t.Fatalf("commercial order number changed dispatch behavior: %+v", created)
		}
	})
}
