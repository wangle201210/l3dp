// This file connects the production SF simple-MD5 HTTP client to rollback-only PostgreSQL shipment and order lifecycles.
// The loopback carrier independently checks original UTF-8 signatures; no real pickup, payment or refund request leaves the test.

package integrationtest

import (
	"context"
	"crypto/md5" // The public SF protocol requires this digest; it is not a password hash.
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lina-core/pkg/plugin/capability/cachecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// sfLifecycleRequest reads the official wire fields independently of the production protocol's private DTOs.
type sfLifecycleRequest struct {
	Number          string          `json:"orderId"`
	Language        json.RawMessage `json:"language"`
	Product         int             `json:"expressTypeId"`
	PayMethod       int             `json:"payMethod"`
	MonthlyCard     string          `json:"monthlyCard"`
	ParcelQty       int             `json:"parcelQty"`
	Weight          json.Number     `json:"totalWeight"`
	PickupStart     string          `json:"sendStartTm"`
	CallCourier     int             `json:"isDocall"`
	Action          int             `json:"dealType"`
	TrackingType    int             `json:"trackingType"`
	TrackingNumbers []string        `json:"trackingNumber"`
	Method          int             `json:"methodType"`
	Contacts        []struct {
		Type    int    `json:"contactType"`
		Name    string `json:"contact"`
		Phone   string `json:"mobile"`
		Country string `json:"country"`
		Address string `json:"address"`
	} `json:"contactInfoList"`
	Cargo []struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	} `json:"cargoDetails"`
	Extra []struct {
		Name  string `json:"attrName"`
		Value string `json:"attrVal"`
	} `json:"extraInfoList"`
}

// sfPendingShipmentOrder reaches real approved production before handing its frozen addresses to the carrier service.
// Payment facts use the existing explicit fixture substitute; only SF transport uses the production HTTP implementation here.
func sfPendingShipmentOrder(t *testing.T, f *transactionFixture, key string) ordering.Order {
	t.Helper()
	o, _, _ := f.placeAndPay(t, key)
	requireNoError(t, f.orders.Review(f.ctx, o.ID, o.Version, true, "模型可打印"))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Assign(f.ctx, o.ID, o.Version, f.factoryID, "安排工厂生产"))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.Producing)))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.PendingShipment)))
	return f.order(t, o.ID)
}

// TestSFCancellationRecovery verifies that an ambiguous search only permits checking the original cancellation.
func TestSFCancellationRecovery(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		row := makeUndispatchedShipment(t, f, domain.Unknown)
		isolateRecoveryQueues(t, f, row.OrderId, row.Id)
		tracking := "SF-" + row.RequestNo
		requireNoError(t, f.logistics.Apply(f.ctx, integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Ordered), TrackingNo: tracking}))
		var cancellations atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in sfLifecycleRequest
			if err := json.Unmarshal([]byte(r.FormValue("msgData")), &in); err != nil || in.Number != row.RequestNo {
				t.Error("wrong original number", err)
				return
			}
			var business any
			switch r.FormValue("serviceCode") {
			case "EXP_RECE_SEARCH_ORDER_RESP":
				business = map[string]any{"success": false, "errorCode": 8037, "msgData": nil}
			case "EXP_RECE_UPDATE_ORDER":
				if in.Action != 2 {
					t.Error("not a cancellation")
				}
				switch cancellations.Add(1) {
				case 1:
					w.WriteHeader(http.StatusGatewayTimeout)
					return
				case 2:
					business = map[string]any{"orderId": "wrong", "resStatus": 2}
				case 3:
					business = map[string]any{"orderId": in.Number, "errorCode": 8037, "resStatus": 2}
				default:
					business = map[string]any{"orderId": in.Number, "resStatus": 2}
				}
			default:
				t.Error("unexpected SF operation")
				return
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"apiResultCode": "A1000", "apiResultData": business}); err != nil {
				t.Error(err)
			}
		}))
		defer server.Close()
		remote, err := integration.New(integration.Config{SF: integration.SFConfig{BaseURL: server.URL, PartnerID: "test", Checkword: "test"}}, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
		requireNoError(t, err)
		svc, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		expire := func() {
			past := time.Now().UTC().Add(-2 * time.Minute)
			_, err := dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
			requireNoError(t, err)
		}
		_, err = svc.Retry(f.ctx, row.Id)
		requireCode(t, err, domain.CodeUnavailable)
		if cancellations.Load() != 0 {
			t.Fatal("unrequested cancellation")
		}
		requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
		requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeConflict)
		requireCode(t, svc.Handover(f.ctx, row.Id), domain.CodeConflict)
		assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: row.Id, SourceEventKey: "cancel_requested"}), 1)
		// The factory can report handover after the cancellation lease expires, even
		// when the carrier never collected the parcel. Keep verifying the original.
		expire()
		requireNoError(t, svc.Handover(f.ctx, row.Id))
		restarted, err := logistics.New(f.actor, f.orders, remote)
		requireNoError(t, err)
		_, err = restarted.Retry(f.ctx, row.Id)
		requireCode(t, err, domain.CodeConflict)
		expire()
		requireCode(t, restarted.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
		assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Ordered, TrackingNo: tracking}).WhereNotNull("handed_over_at"), 1)
		expire()
		requireNoError(t, restarted.ProcessPending(f.ctx, 1))
		requireNoError(t, restarted.Cancel(f.ctx, row.Id))
		assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Cancelled, TrackingNo: tracking}).WhereNotNull("handed_over_at"), 1)
		if cancellations.Load() != 4 || f.order(t, row.OrderId).Status != string(domain.PendingShipment) {
			t.Fatal("unexpected carrier attempts or commercial progress")
		}
	})
}

// TestSFUnserviceable checks explicit refusals through the real SF client, scheduler and manual entry points.
func TestSFUnserviceable(t *testing.T) {
	for _, scenario := range []string{"create", "scheduler", "cancel", "existing-waybill", "returned-waybill", "child-only", "wrong-order"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					var in sfLifecycleRequest
					if err := json.Unmarshal([]byte(r.FormValue("msgData")), &in); err != nil {
						t.Error(err)
						return
					}
					code := "EXP_RECE_SEARCH_ORDER_RESP"
					if scenario == "create" || scenario == "returned-waybill" {
						code = "EXP_RECE_CREATE_ORDER"
					}
					if r.FormValue("serviceCode") != code {
						t.Errorf("unexpected SF operation %s", r.FormValue("serviceCode"))
					}
					data := map[string]any{"orderId": in.Number, "filterResult": 3}
					if scenario == "wrong-order" {
						data["orderId"] = "another-request"
					}
					switch scenario {
					case "returned-waybill":
						data["waybillNoInfoList"] = []map[string]any{{"waybillType": 2, "waybillNo": "SF-child"}, {"waybillType": "1", "waybillNo": "SF-concurrent"}}
					case "child-only":
						data["waybillNoInfoList"] = []map[string]any{{"waybillType": 2, "waybillNo": "SF-child"}}
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"apiResultCode": "A1000", "apiResultData": map[string]any{"success": true, "errorCode": "S0000", "msgData": data}}); err != nil {
						t.Error(err)
					}
				}))
				defer server.Close()
				remote, err := integration.New(integration.Config{SF: integration.SFConfig{BaseURL: server.URL, PartnerID: "test", Checkword: "test", PayMethod: 1}}, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
				requireNoError(t, err)
				svc, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				request := logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"模型"}`), PickupStart: time.Now().Add(time.Hour).UnixMilli()}
				var orderID int64
				if scenario == "create" || scenario == "returned-waybill" {
					orderID = sfPendingShipmentOrder(t, f, "sf-refusal").ID
					_, err = svc.Create(f.ctx, orderID, request)
				} else {
					row := makeUndispatchedShipment(t, f, domain.Unknown)
					orderID = row.OrderId
					isolateRecoveryQueues(t, f, orderID, row.Id)
					switch scenario {
					case "cancel":
						err = svc.Cancel(f.ctx, row.Id)
					case "existing-waybill":
						requireNoError(t, svc.Apply(f.ctx, integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Ordered), TrackingNo: "SF-concurrent"}))
						_, err = svc.Retry(f.ctx, row.Id)
					case "wrong-order":
						_, err = svc.Retry(f.ctx, row.Id)
						requireCode(t, err, domain.CodeConflict)
						assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Unknown}), 1)
						return
					default:
						err = svc.ProcessPending(f.ctx, 1)
					}
				}
				requireNoError(t, err)
				detail, err := svc.Get(f.ctx, orderID, ordering.Platform)
				requireNoError(t, err)
				shipment := detail.Shipment
				if calls.Load() != 1 || !strings.Contains(shipment.LastError, "不可收派") || f.order(t, orderID).Status != string(domain.PendingShipment) {
					t.Fatalf("refusal triggered another operation or lost its diagnostic: calls=%d shipment=%+v", calls.Load(), shipment)
				}
				if scenario == "existing-waybill" || scenario == "returned-waybill" {
					if shipment.Status == string(domain.Cancelled) || shipment.TrackingNo != "SF-concurrent" {
						t.Fatalf("a conflicting refusal must preserve the existing waybill: %+v", shipment)
					}
					requireCode(t, svc.Apply(f.ctx, integration.ShipmentResult{Number: shipment.RequestNo, State: string(domain.Failed)}), domain.CodeConflict)
					return
				}
				if scenario == "child-only" {
					if shipment.Status != string(domain.Unknown) || shipment.TrackingNo != "" || len(detail.Events) != 0 {
						t.Fatalf("refusal with only a child waybill published an unverified number or released the booking: %+v", detail)
					}
					_, err := svc.ResolveWaybill(f.ctx, "SF-child")
					requireCode(t, err, domain.CodeNotFound)
					requireNoError(t, svc.Apply(f.ctx, integration.ShipmentResult{Number: shipment.RequestNo, Unserviceable: true, UnverifiedWaybill: true}))
					assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: shipment.ID}), 1)
					for _, view := range []ordering.View{ordering.Customer, ordering.Merchant} {
						visible, err := svc.Get(f.ctx, orderID, view)
						requireNoError(t, err)
						if visible.Shipment.TrackingNo != "" || visible.Shipment.LastError != "" || len(visible.Events) != 0 {
							t.Fatalf("child waybill evidence leaked to %s: %+v", view, visible)
						}
					}
					// A new worker must retain the conflict even if SF later reports no order or no waybill.
					past := time.Now().UTC().Add(-2 * time.Minute)
					_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: shipment.ID}).Data(do.Shipment{LastAttemptAt: &past, NextActionAt: &past}).Update()
					requireNoError(t, err)
					carrier := &dispatchCarrier{}
					restarted, err := logistics.New(f.actor, f.orders, carrier)
					requireNoError(t, err)
					_, err = restarted.Retry(f.ctx, shipment.ID)
					requireCode(t, err, domain.CodeConflict)
					requireCode(t, restarted.Cancel(f.ctx, shipment.ID), domain.CodeConflict)
					if carrier.queries != 2 || carrier.creates != 0 {
						t.Fatal("a contradictory SF absence permitted rebooking")
					}
					requireNoError(t, restarted.Apply(f.ctx, integration.ShipmentResult{Number: shipment.RequestNo, Unserviceable: true}))
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: shipment.ID, Status: domain.Unknown}), 1)
					requireNoError(t, restarted.Apply(f.ctx, integration.ShipmentResult{Number: shipment.RequestNo, State: string(domain.Ordered), TrackingNo: "SF-mother"}))
					assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: shipment.ID, Status: domain.Ordered, TrackingNo: "SF-mother"}), 1)
					return
				}
				if shipment.Status != string(domain.Cancelled) || shipment.TrackingNo != "" {
					t.Fatalf("confirmed refusal did not release the booking: %+v", shipment)
				}
				request.Product = "1"
				rebooked, err := f.logistics.Create(f.ctx, orderID, request)
				requireNoError(t, err)
				if rebooked.RequestNo == shipment.RequestNo || rebooked.Product != "1" || len(f.remote.shipments) != 1 {
					t.Fatal("the corrected booking did not get a fresh request")
				}
			})
		})
	}
}

// TestSFQueryWaybill keeps the original verified waybill across route failures and conflicting later queries.
func TestSFQueryWaybill(t *testing.T) {
	for _, scenario := range []string{"scheduler", "cancel", "interrupted", "invalid-route", "replaced-waybill"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				row := makeUndispatchedShipment(t, f, domain.Unknown)
				isolateRecoveryQueues(t, f, row.OrderId, row.Id)
				tracking := "SF-" + row.RequestNo
				ctx, interrupt := context.WithCancel(f.ctx)
				defer interrupt()
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var data any
					switch r.FormValue("serviceCode") {
					case "EXP_RECE_SEARCH_ORDER_RESP":
						number := tracking
						if scenario == "replaced-waybill" {
							number = "SF-another"
						}
						data = map[string]any{"orderId": row.RequestNo, "filterResult": 2, "waybillNoInfoList": []map[string]any{{"waybillType": 1, "waybillNo": number}}}
					case "EXP_RECE_SEARCH_ROUTES":
						if scenario == "interrupted" {
							interrupt()
							return
						}
						if scenario == "scheduler" || scenario == "cancel" {
							w.WriteHeader(http.StatusServiceUnavailable)
							return
						}
						data = map[string]any{"routeResps": []map[string]any{{"orderId": row.RequestNo, "mailNo": "SF-another", "routes": []map[string]any{{"opCode": "80", "acceptTime": "2026-12-03 12:00:00"}}}}}
					default:
						t.Errorf("unexpected operation on uncertain SF routes: %s", r.FormValue("serviceCode"))
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"apiResultCode": "A1000", "apiResultData": map[string]any{"success": true, "msgData": data}}); err != nil {
						t.Error(err)
					}
				}))
				t.Cleanup(server.Close)
				remote, err := integration.New(integration.Config{SF: integration.SFConfig{BaseURL: server.URL, PartnerID: "test", Checkword: "test"}}, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
				requireNoError(t, err)
				svc, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				switch scenario {
				case "scheduler":
					requireCode(t, svc.ProcessPending(f.ctx, 1), domain.CodeUnavailable)
				case "cancel":
					requireCode(t, svc.Cancel(f.ctx, row.Id), domain.CodeUnavailable)
				case "interrupted":
					_, err = svc.Retry(ctx, row.Id)
					requireCode(t, err, domain.CodeUnavailable)
				default:
					if scenario == "replaced-waybill" {
						requireNoError(t, svc.Apply(f.ctx, integration.ShipmentResult{Number: row.RequestNo, State: string(domain.Ordered), TrackingNo: tracking}))
					}
					_, err = svc.Retry(f.ctx, row.Id)
					requireCode(t, err, domain.CodeConflict)
				}
				id, err := svc.ResolveWaybill(f.ctx, tracking)
				if err != nil || id != row.Id {
					t.Fatalf("verified waybill lost after route failure: shipment=%d error=%v", id, err)
				}
				// A contradictory absence after restart must never release or redispatch this request.
				carrier := &dispatchCarrier{}
				restarted, err := logistics.New(f.actor, f.orders, carrier)
				requireNoError(t, err)
				_, err = restarted.Retry(f.ctx, row.Id)
				requireCode(t, err, domain.CodeConflict)
				requireCode(t, restarted.Cancel(f.ctx, row.Id), domain.CodeConflict)
				if carrier.queries != 2 || carrier.creates != 0 || f.order(t, row.OrderId).Status != string(domain.PendingShipment) {
					t.Fatal("conflicting route results advanced or recreated the order")
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: row.Id, Status: domain.Ordered, TrackingNo: tracking}), 1)
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: row.Id}), 0)
				// The next verified route for the original waybill must still advance shipping.
				shipment := logistics.Shipment{RequestNo: row.RequestNo, TrackingNo: tracking}
				requireNoError(t, restarted.Apply(f.ctx, routeResult(shipment, domain.PickedUp, time.Now().UTC())))
				if f.order(t, row.OrderId).Status != string(domain.Shipped) {
					t.Fatal("a verified pickup did not recover after the failed route query")
				}
			})
		})
	}
}

// TestSFHTTPToPostgresLifecycle proves signed SF forms, sandbox order-only routes, deduplication and explicit completion together.
func TestSFHTTPToPostgresLifecycle(t *testing.T) {
	for _, confirmer := range []ordering.View{ordering.Customer, ordering.Platform} {
		t.Run(string(confirmer), func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				var (
					mu                          sync.Mutex
					calls                       = make(map[string]int)
					requestIDs                  = make(map[string]bool)
					waybills                    = make(map[string]string)
					mainNumber, cancelledNumber string
					routeStage                  domain.Status
					start                       = time.Now().UTC().Truncate(time.Second).Add(time.Hour)
					zone                        = time.FixedZone("Asia/Shanghai", 8*60*60)
				)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					mu.Lock()
					defer mu.Unlock()
					if r.Method != http.MethodPost || r.URL.Path != "/std/service" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
						t.Error("SF standard services must use the configured POST form endpoint")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if err := r.ParseForm(); err != nil {
						t.Errorf("parse SF form: %v", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					var (
						data      = r.PostForm.Get("msgData")
						timestamp = r.PostForm.Get("timestamp")
						requestID = r.PostForm.Get("requestID")
						digest    = md5.Sum([]byte(data + timestamp + "fixture-SF-secret-保密"))
						code      = r.PostForm.Get("serviceCode")
						in        sfLifecycleRequest
					)
					milliseconds, err := strconv.ParseInt(timestamp, 10, 64)
					if err != nil || time.Since(time.UnixMilli(milliseconds)).Abs() > time.Minute || requestID == "" || requestIDs[requestID] || r.PostForm.Get("partnerID") != "fixture-SF-partner" || r.PostForm.Get("msgDigest") != base64.StdEncoding.EncodeToString(digest[:]) {
						t.Error("SF form did not sign the original UTF-8 data and timestamp with a fresh request ID")
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					if err = json.Unmarshal([]byte(data), &in); err != nil {
						t.Errorf("decode SF message: %v", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					requestIDs[requestID] = true
					calls[code]++
					var response any
					switch code {
					case "EXP_RECE_CREATE_ORDER":
						if in.Number == "" || waybills[in.Number] != "" || in.Product != 2 || in.PayMethod != 1 || in.MonthlyCard != "" || in.ParcelQty != 1 || in.Weight.String() != "0.125" || in.CallCourier != 1 || string(in.Language) != `"zh-CN"` || in.PickupStart != start.In(zone).Format(time.DateTime) {
							t.Error("SF create changed the original request, product, exact weight or pickup intent")
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						if len(in.Contacts) != 2 || in.Contacts[0].Type != 1 || in.Contacts[0].Name != "factory" || in.Contacts[0].Phone != "13900000001" || in.Contacts[0].Address != "工厂地址2号" || in.Contacts[1].Type != 2 || in.Contacts[1].Name != "owner" || in.Contacts[1].Phone != "13800000001" || in.Contacts[1].Address != "客户地址1号" || in.Contacts[0].Country != "CN" || in.Contacts[1].Country != "CN" {
							t.Error("SF create lost the frozen factory/customer contacts")
						}
						if len(in.Cargo) != 1 || in.Cargo[0].Name != "3D打印 & + ~ *" || in.Cargo[0].Count != 1 || !strings.Contains(data, "打印") || len(in.Extra) != 1 || in.Extra[0].Name != "pickupAppointEndTime" || in.Extra[0].Value != start.Add(time.Hour).In(zone).Format(time.DateTime) {
							t.Error("SF create lost UTF-8 cargo text or the declared pickup end")
						}
						waybills[in.Number] = "SF" + strconv.Itoa(1000000000+len(waybills))
						if mainNumber == "" {
							mainNumber = in.Number
						}
						response = map[string]any{"orderId": in.Number, "filterResult": 2, "waybillNoInfoList": []map[string]any{{"waybillType": 1, "waybillNo": waybills[in.Number]}}}
					case "EXP_RECE_SEARCH_ORDER_RESP":
						if waybills[in.Number] == "" || string(in.Language) != `"zh-CN"` {
							t.Error("SF lookup did not reuse an existing merchant request")
						}
						response = map[string]any{"orderId": in.Number, "filterResult": "2", "waybillNoInfoList": []map[string]any{{"waybillType": "1", "waybillNo": waybills[in.Number]}}}
					case "EXP_RECE_SEARCH_ROUTES":
						if len(in.TrackingNumbers) != 1 || in.TrackingType != 2 || in.Method != 1 || string(in.Language) != "0" || waybills[in.TrackingNumbers[0]] == "" {
							t.Error("SF routes must query one original order number after its waybill lookup")
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						number := in.TrackingNumbers[0]
						routes := []map[string]any{}
						if number == mainNumber && (routeStage == domain.PickedUp || routeStage == domain.Delivered) {
							routes = append(routes, map[string]any{"opCode": "54", "acceptTime": "2026-12-03 10:00:00", "acceptAddress": "深圳转运点", "remark": "已收取快件"})
						}
						if number == mainNumber && routeStage == domain.Delivered {
							// Deliberately reverse provider order so the real parser must sort stable carrier facts.
							routes = slices.Insert(routes, 0, map[string]any{"opCode": "80", "acceptTime": "2026-12-03 12:00:00", "acceptAddress": "深圳收件点", "remark": "已签收"})
						}
						response = map[string]any{"routeResps": []map[string]any{{"mailNo": nil, "orderId": number, "routes": routes}}}
					case "EXP_RECE_UPDATE_ORDER":
						if in.Number == mainNumber || waybills[in.Number] == "" || in.Action != 2 {
							t.Error("SF cancellation reached the wrong or already-collected shipment")
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						cancelledNumber = in.Number
						response = map[string]any{"orderId": in.Number, "resStatus": 2}
					default:
						t.Errorf("unexpected SF service %s", code)
						w.WriteHeader(http.StatusNotFound)
						return
					}
					if code != "EXP_RECE_UPDATE_ORDER" {
						response = map[string]any{"success": true, "errorCode": "S0000", "msgData": response}
					}
					body, err := json.Marshal(response)
					if err != nil {
						t.Errorf("encode SF business response: %v", err)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					if err = json.NewEncoder(w).Encode(map[string]any{"apiResultCode": "A1000", "apiResultData": string(body)}); err != nil {
						t.Errorf("encode SF response wrapper: %v", err)
					}
				}))
				defer server.Close()
				remote, err := integration.New(integration.Config{SF: integration.SFConfig{BaseURL: server.URL + "/std/service", PartnerID: "fixture-SF-partner", Checkword: "fixture-SF-secret-保密", PayMethod: 1}}, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
				requireNoError(t, err)
				svc, err := logistics.New(f.actor, f.orders, remote)
				requireNoError(t, err)
				o := sfPendingShipmentOrder(t, f, "SF-main")
				request := logistics.Request{Product: "2", Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"3D打印 & + ~ *"}`), PickupStart: start.UnixMilli(), PickupEnd: start.Add(time.Hour).UnixMilli()}
				shipment, err := svc.Create(f.ctx, o.ID, request)
				requireNoError(t, err)
				if shipment.Status != string(domain.Ordered) || shipment.TrackingNo == "" || shipment.PickedUpAt != 0 || f.order(t, o.ID).Status != string(domain.PendingShipment) {
					t.Fatalf("accepted carrier request invented shipping or lost the waybill: %+v", shipment)
				}
				again, err := svc.Create(f.ctx, o.ID, request)
				requireNoError(t, err)
				if again.ID != shipment.ID || again.RequestNo != shipment.RequestNo || again.TrackingNo != shipment.TrackingNo {
					t.Fatal("repeat creation allocated another local request or SF waybill")
				}
				requireNoError(t, svc.Handover(f.ctx, shipment.ID))
				o = f.order(t, o.ID)
				if o.Status != string(domain.PendingShipment) {
					t.Fatal("factory handoff substituted for carrier pickup")
				}
				requireCode(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer), domain.CodeConflict)
				mu.Lock()
				routeStage = domain.PickedUp
				mu.Unlock()
				picked, err := svc.Retry(f.ctx, shipment.ID)
				requireNoError(t, err)
				o = f.order(t, o.ID)
				if picked.Status != string(domain.PickedUp) || picked.PickedUpAt == 0 || picked.DeliveredAt != 0 || o.Status != string(domain.Shipped) || o.DeliveredAt != 0 {
					t.Fatalf("authenticated pickup did not remain distinct from signature: shipment=%+v order=%+v", picked, o)
				}
				requireCode(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer), domain.CodeConflict)
				requireCode(t, svc.Cancel(f.ctx, shipment.ID), domain.CodeConflict)
				mu.Lock()
				routeStage = domain.Delivered
				mu.Unlock()
				for range 2 {
					delivered, err := svc.Retry(f.ctx, shipment.ID)
					requireNoError(t, err)
					if delivered.Status != string(domain.Delivered) || delivered.DeliveredAt == 0 || delivered.PickedUpAt != picked.PickedUpAt {
						t.Fatalf("SF signature lost its original pickup: %+v", delivered)
					}
				}
				o = f.order(t, o.ID)
				if o.Status != string(domain.Shipped) || o.DeliveredAt == 0 || o.CompletedAt != 0 {
					t.Fatalf("SF signature must await explicit customer/platform completion: %+v", o)
				}
				assertRows(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: shipment.ID}), 2)
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventShipped}), 1)
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventDelivered}), 1)
				var (
					pickupEvent    *entity.ShipmentEvent
					carrierPayload struct {
						Code string `json:"carrierCode"`
					}
				)
				requireNoError(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: shipment.ID, EventType: domain.PickedUp}).Scan(&pickupEvent))
				if pickupEvent == nil {
					t.Fatal("authenticated pickup did not persist its carrier event")
				}
				requireNoError(t, json.Unmarshal([]byte(pickupEvent.Payload), &carrierPayload))
				if carrierPayload.Code != "54" {
					t.Fatal("normalizing pickup discarded the original carrier operation code")
				}
				requireNoError(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer))
				requireNoError(t, f.orders.Complete(f.ctx, o.ID, o.Version, confirmer))
				if completed := f.order(t, o.ID); completed.Status != string(domain.Completed) || completed.CompletedAt == 0 {
					t.Fatal("explicit completion did not persist after signed delivery")
				}
				assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventCompleted}), 1)
				cancelOrder := sfPendingShipmentOrder(t, f, "SF-cancel")
				cancelShipment, err := svc.Create(f.ctx, cancelOrder.ID, request)
				requireNoError(t, err)
				if cancelShipment.RequestNo == shipment.RequestNo || cancelShipment.TrackingNo == shipment.TrackingNo {
					t.Fatal("separate cancellation order reused the delivered shipment identity")
				}
				requireNoError(t, svc.Cancel(f.ctx, cancelShipment.ID))
				requireNoError(t, svc.Cancel(f.ctx, cancelShipment.ID))
				cancelDetail, err := svc.Get(f.ctx, cancelOrder.ID, ordering.Platform)
				requireNoError(t, err)
				if cancelDetail.Shipment.Status != string(domain.Cancelled) || cancelDetail.Shipment.PickedUpAt != 0 || f.order(t, cancelOrder.ID).Status != string(domain.PendingShipment) {
					t.Fatal("carrier cancellation fabricated collection or cancelled the commercial order")
				}
				mu.Lock()
				defer mu.Unlock()
				if cancelledNumber != cancelShipment.RequestNo || calls["EXP_RECE_CREATE_ORDER"] != 2 || calls["EXP_RECE_SEARCH_ORDER_RESP"] != 5 || calls["EXP_RECE_SEARCH_ROUTES"] != 5 || calls["EXP_RECE_UPDATE_ORDER"] != 1 {
					t.Fatalf("carrier lifecycle resent creation, skipped query or cancelled a collected shipment: %+v", calls)
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: o.ID}), 1)
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: cancelOrder.ID}), 1)
			})
		})
	}
}
