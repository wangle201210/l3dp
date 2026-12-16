// This file proves system-context recovery against real PostgreSQL, including late payment and pre-dispatch crash boundaries.
// Provider substitutes expose explicit verified facts or errors; unknown requests never receive invented successful outcomes.

package integrationtest

import (
	"context"
	"encoding/json"
	"fmt"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// TestSFOfficialAbsenceRecovery connects the real HTTP classifier to the real DB worker; generic/transport failures never dispatch.
func TestSFOfficialAbsenceRecovery(t *testing.T) {
	for _, scenario := range []string{"6150", "8024", "8018", "4001", "http-error", "network-error"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				original := makeUndispatchedShipment(t, f, domain.Unknown)
				isolateRecoveryQueues(t, f, original.OrderId, original.Id)
				queries, creates := 0, 0
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if err := r.ParseForm(); err != nil {
						t.Error(err)
					}
					var request struct {
						Number  string   `json:"orderId"`
						Numbers []string `json:"trackingNumber"`
					}
					decodeErr := json.Unmarshal([]byte(r.Form.Get("msgData")), &request)
					routeMatches := r.Form.Get("serviceCode") == "EXP_RECE_SEARCH_ROUTES" && len(request.Numbers) == 1 && request.Numbers[0] == original.RequestNo
					if decodeErr != nil || (request.Number != original.RequestNo && !routeMatches) {
						t.Error("provider operation changed the original merchant request number")
					}
					var body string
					switch r.Form.Get("serviceCode") {
					case "EXP_RECE_SEARCH_ORDER_RESP":
						queries++
						if scenario == "http-error" {
							w.WriteHeader(http.StatusServiceUnavailable)
						}
						body = fmt.Sprintf(`{"apiResultCode":"A1000","apiResultData":{"success":false,"errorCode":%q,"msgData":null}}`, scenario)
						if creates > 0 {
							body = fmt.Sprintf(`{"apiResultCode":"A1000","apiResultData":{"success":true,"errorCode":"S0000","msgData":{"orderId":%q,"filterResult":2,"waybillNoInfoList":[{"waybillType":1,"waybillNo":"SF-real-protocol-fixture"}]}}}`, original.RequestNo)
						}
					case "EXP_RECE_CREATE_ORDER":
						creates++
						body = fmt.Sprintf(`{"apiResultCode":"A1000","apiResultData":{"success":true,"errorCode":"S0000","msgData":{"orderId":%q,"filterResult":2,"waybillNoInfoList":[{"waybillType":1,"waybillNo":"SF-real-protocol-fixture"}]}}}`, original.RequestNo)
					case "EXP_RECE_SEARCH_ROUTES":
						body = `{"apiResultCode":"A1000","apiResultData":{"success":true,"errorCode":"S0000","msgData":{"routeResps":[{"mailNo":"SF-real-protocol-fixture","routes":[{"acceptTime":"2026-11-30 12:00:00","acceptAddress":"深圳","opcode":"50","remark":"已揽收"},{"acceptTime":"2026-11-30 12:30:00","acceptAddress":"深圳","opcode":"9999","remark":"保留未识别事实"},{"acceptTime":"2026-11-30 13:00:00","acceptAddress":"深圳","opcode":"80","remark":"已签收"}]}]}}}`
					default:
						t.Errorf("unexpected carrier service %q", r.Form.Get("serviceCode"))
					}
					if _, err := fmt.Fprint(w, body); err != nil {
						t.Error(err)
					}
				}))
				t.Cleanup(server.Close)
				if scenario == "network-error" {
					server.Close()
				}
				remote, err := integration.New(integration.Config{SF: integration.SFConfig{PartnerID: "fixture-partner", Checkword: "fixture-checkword", BaseURL: server.URL}}, server.Client(), struct{ cachecap.Service }{}, struct{ lockcap.Service }{})
				requireNoError(t, err)
				actor := &systemOnlyAccess{}
				workerOrders, err := ordering.New(actor, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
				requireNoError(t, err)
				worker, err := logistics.New(actor, workerOrders, remote)
				requireNoError(t, err)
				err = worker.ProcessPending(f.ctx, 1)
				var current *entity.Shipment
				requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: original.Id}).Scan(&current))
				if scenario == "6150" || scenario == "8024" {
					requireNoError(t, err)
					if queries != 1 || creates != 1 || current.Status != string(domain.Ordered) || current.TrackingNo != "SF-real-protocol-fixture" {
						t.Fatalf("explicit absence did not recover once under the original number: %+v queries=%d creates=%d", current, queries, creates)
					}
					past := time.Now().UTC().Add(-time.Minute)
					_, err = dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: original.Id}).Data(do.Shipment{NextActionAt: &past}).Update()
					requireNoError(t, err)
					requireNoError(t, worker.ProcessPending(f.ctx, 1))
					var events []*entity.ShipmentEvent
					requireNoError(t, dao.ShipmentEvent.Ctx(f.ctx).Where(do.ShipmentEvent{ShipmentId: original.Id}).OrderAsc("event_at").Scan(&events))
					if len(events) != 3 || creates != 1 {
						t.Fatalf("expected three classified carrier facts without redispatch: events=%+v creates=%d", events, creates)
					}
					for i, expected := range []struct{ kind, code string }{{"picked_up", "50"}, {"unknown", "9999"}, {"delivered", "80"}} {
						var payload struct {
							CarrierCode string `json:"carrierCode"`
						}
						requireNoError(t, json.Unmarshal([]byte(events[i].Payload), &payload))
						if events[i].EventType != expected.kind || payload.CarrierCode != expected.code {
							t.Fatalf("canonical event or original carrier code lost: event=%+v payload=%+v", events[i], payload)
						}
					}
				} else {
					requireCode(t, err, domain.CodeUnavailable)
					if creates != 0 || current.Status != string(domain.Unknown) || current.TrackingNo != "" {
						t.Fatalf("uncertain provider error dispatched or released the request: %+v creates=%d", current, creates)
					}
				}
				if current.RequestNo != original.RequestNo || current.AttemptNo != 1 || actor.calls != 0 {
					t.Fatal("worker changed the request identity or required a user session")
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: original.OrderId}), 1)
			})
		})
	}
}

// systemOnlyAccess rejects every actor lookup so recovery cannot accidentally depend on a customer or platform session.
type systemOnlyAccess struct{ calls int }

func (a *systemOnlyAccess) HasShopIdentity(context.Context) (bool, error) {
	a.calls++
	return false, domain.Denied()
}

func (a *systemOnlyAccess) RegisteredCustomer(context.Context) (int64, error) {
	a.calls++
	return 0, domain.Denied()
}
func (a *systemOnlyAccess) Customer(context.Context) (int64, error) {
	a.calls++
	return 0, domain.Denied()
}
func (a *systemOnlyAccess) Shop(context.Context) (int64, error) { a.calls++; return 0, domain.Denied() }
func (a *systemOnlyAccess) User(context.Context) (string, error) {
	a.calls++
	return "", domain.Denied()
}
func (a *systemOnlyAccess) Operator(context.Context, string) (string, error) {
	a.calls++
	return "", domain.Denied()
}

// recoveryProvider retains explicit original-number states and records the actual lookup/close/create sequence.
type recoveryProvider struct {
	integration.Service
	payment         integration.PaymentResult
	queryErr        error
	closeErr        error
	stillUncertain  bool
	payDuringClose  bool
	queries         []string
	closes          []string
	shipment        integration.ShipmentResult
	shipmentErr     error
	created         []integration.ShipmentRequest
	shipmentQueries []string
}

func (r *recoveryProvider) QueryPayment(_ context.Context, number string) (integration.PaymentResult, error) {
	r.queries = append(r.queries, number)
	if r.queryErr != nil {
		return integration.PaymentResult{}, r.queryErr
	}
	if r.payment.Number != number {
		return integration.PaymentResult{}, domain.Unavailable(gerror.New("test provider has no registered payment"))
	}
	return r.payment, nil
}

func (r *recoveryProvider) ClosePayment(_ context.Context, number string) error {
	r.closes = append(r.closes, number)
	if r.closeErr != nil {
		return r.closeErr
	}
	if r.payment.Number != number {
		return domain.Unavailable(gerror.New("test provider has no registered closeable payment"))
	}
	if r.payDuringClose {
		r.payment.State = string(domain.Success)
		r.payment.TransactionID = "gateway-" + number
		r.payment.PaidAt = time.Now().UTC()
	} else if !r.stillUncertain {
		r.payment.State = string(domain.Closed)
	}
	return nil
}

func (r *recoveryProvider) QueryShipment(_ context.Context, number string) (integration.ShipmentResult, error) {
	r.shipmentQueries = append(r.shipmentQueries, number)
	if r.shipmentErr != nil {
		return integration.ShipmentResult{}, r.shipmentErr
	}
	if r.shipment.Number != number {
		return integration.ShipmentResult{}, domain.Unavailable(gerror.New("test provider has no registered shipment query"))
	}
	return r.shipment, nil
}

func (r *recoveryProvider) CreateShipment(_ context.Context, input integration.ShipmentRequest) (integration.ShipmentResult, error) {
	if r.shipment.Number != input.Number || r.shipment.State != string(domain.Failed) {
		return integration.ShipmentResult{}, domain.Conflict()
	}
	r.created = append(r.created, input)
	r.shipment = integration.ShipmentResult{Number: input.Number, State: string(domain.Ordered), CarrierOrderNo: input.Number, TrackingNo: "SF-recovered-" + input.Number}
	return r.shipment, nil
}

// isolateRecoveryQueues temporarily defers unrelated test-database rows inside the outer rollback transaction.
// This makes global worker entry tests independent of preexisting data without deleting records or persisting scheduling changes.
func isolateRecoveryQueues(t *testing.T, f *transactionFixture, orderID, shipmentID int64) {
	t.Helper()
	future := time.Now().UTC().Add(24 * time.Hour)
	_, err := dao.Order.Ctx(f.ctx).Where(do.Order{Status: domain.PendingPayment}).WhereNot("id", orderID).WhereLTE("payment_expires_at", time.Now().UTC()).Data(do.Order{PaymentExpiresAt: &future}).Update()
	requireNoError(t, err)
	_, err = dao.Payment.Ctx(f.ctx).WhereNot("order_id", orderID).WhereIn("status", []domain.Status{domain.Created, domain.Waiting, domain.Unknown}).Data(do.Payment{NextActionAt: &future}).Update()
	requireNoError(t, err)
	_, err = dao.Refund.Ctx(f.ctx).WhereIn("status", []domain.Status{domain.ReviewPending, domain.Processing, domain.Unknown, domain.Failed}).Data(do.Refund{NextActionAt: &future}).Update()
	requireNoError(t, err)
	_, err = dao.Shipment.Ctx(f.ctx).WhereNot("id", shipmentID).WhereIn("status", []domain.Status{domain.Created, domain.Unknown, domain.Ordered, domain.PickedUp, domain.Failed}).Data(do.Shipment{NextActionAt: &future}).Update()
	requireNoError(t, err)
}

// TestThreeDayOrderExpiry covers idempotent placement and legacy deadlines, both absent and longer than 72 hours.
func TestThreeDayOrderExpiry(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		const window = 72 * time.Hour
		o, err := f.orders.Place(f.ctx, f.selection("three-days"))
		requireNoError(t, err)
		if delta := time.UnixMilli(o.PaymentExpiresAt).Sub(time.UnixMilli(o.CreatedAt)); (delta - window).Abs() > time.Second {
			t.Fatalf("expected a three-day payment window, got %s", delta)
		}
		replay, err := f.orders.Place(f.ctx, f.selection("three-days"))
		requireNoError(t, err)
		if replay.PaymentExpiresAt != o.PaymentExpiresAt || replay.ID != o.ID {
			t.Fatal("placement replay extended the payment window")
		}
		isolateRecoveryQueues(t, f, o.ID, 0)
		// Only these rollback fixtures simulate a pre-upgrade order by changing its original creation time.
		legacy := func(age time.Duration) {
			created := time.Now().UTC().Add(-age).Truncate(time.Second)
			_, err := dao.Order.DB().Exec(f.ctx, "UPDATE plugin_l3dp_order SET created_at = ?, payment_expires_at = NULL WHERE id = ?", created, o.ID)
			requireNoError(t, err)
			if got := f.order(t, o.ID).PaymentExpiresAt; got != created.Add(window).UnixMilli() {
				t.Fatalf("incorrect legacy deadline: %d", got)
			}
		}
		legacy(window - time.Minute)
		requireNoError(t, f.payments.ProcessExpired(f.ctx, 10))
		if f.order(t, o.ID).Status != string(domain.PendingPayment) {
			t.Fatal("order expired before the deadline")
		}
		legacy(window)
		input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
		_, err = f.payments.Create(f.ctx, o.ID, input)
		requireCode(t, err, domain.CodeConflict)
		// An explicit deadline from the previous policy must not extend the new cutoff.
		original := f.order(t, o.ID)
		oldExpiry := time.UnixMilli(original.CreatedAt).UTC().Add(7 * 24 * time.Hour)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{PaymentExpiresAt: &oldExpiry}).Update()
		requireNoError(t, err)
		if f.order(t, o.ID).PaymentExpiresAt != original.PaymentExpiresAt {
			t.Fatal("the stored seven-day deadline extended an outstanding order")
		}
		_, err = f.payments.Create(f.ctx, o.ID, input)
		requireCode(t, err, domain.CodeConflict)
		requireCode(t, f.orders.CancelUnpaid(f.ctx, o.ID, ordering.Customer), domain.CodeConflict)
		requireNoError(t, f.payments.ProcessExpired(f.ctx, 10))
		_, err = f.payments.Create(f.ctx, o.ID, input)
		requireCode(t, err, domain.CodeConflict)
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}), 0)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID, Status: domain.Expired}).WhereNull("cancelled_at").WhereNotNull("payment_expires_at"), 1)
		if f.order(t, o.ID).PaymentExpiresAt != original.PaymentExpiresAt {
			t.Fatal("expiry did not persist the actual three-day cutoff")
		}
		for _, view := range []ordering.View{ordering.Customer, ordering.Merchant, ordering.Platform} {
			page, err := f.orders.List(f.ctx, ordering.Query{Keyword: o.OrderNo, Status: string(domain.Expired)}, view)
			requireNoError(t, err)
			if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != o.ID {
				t.Fatalf("%s expired filter did not return order", view)
			}
			var expired int64
			for _, bucket := range page.StatusCounts {
				if bucket.Status == string(domain.Expired) {
					expired = bucket.Count
				}
			}
			if expired != 1 {
				t.Fatalf("%s missing expired status count", view)
			}
		}
	})
}

// TestExpiryBacklogIsolation fills a real scheduler batch with unavailable attempts, then
// verifies local expiry, normal receipts and the next remote batch each make progress.
func TestExpiryBacklogIsolation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		isolateRecoveryQueues(t, f, 0, 0)
		var (
			past    = time.Now().UTC().Add(-time.Hour)
			remote  = &recoveryProvider{queryErr: domain.Unavailable(nil)}
			input   = payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
			overdue []int64
		)
		worker, err := payservice.New(&systemOnlyAccess{}, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		for i := range 51 {
			order, err := f.orders.Place(f.ctx, f.selection(fmt.Sprintf("backlog-%d", i)))
			requireNoError(t, err)
			p, err := f.payments.Create(f.ctx, order.ID, input)
			requireNoError(t, err)
			overdue = append(overdue, order.ID)
			_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{NextActionAt: &past}).Update()
			requireNoError(t, err)
			if i == 50 {
				remote.payment = integration.PaymentResult{Number: p.Number, AmountFen: p.AmountFen, State: string(domain.Closed)}
			}
		}
		local, err := f.orders.Place(f.ctx, f.selection("local-expiry"))
		requireNoError(t, err)
		_, err = dao.Order.Ctx(f.ctx).WhereIn("id", append(overdue, local.ID)).Data(do.Order{PaymentExpiresAt: &past}).Update()
		requireNoError(t, err)

		current, err := f.orders.Place(f.ctx, f.selection("normal-poll"))
		requireNoError(t, err)
		paid, err := f.payments.Create(f.ctx, current.ID, input)
		requireNoError(t, err)
		due := past.Add(time.Minute)
		_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: paid.ID}).Data(do.Payment{NextActionAt: &due}).Update()
		requireNoError(t, err)
		poll := &recoveryProvider{payment: integrationPayment(paid.Number, paid.AmountFen)}
		regular, err := payservice.New(&systemOnlyAccess{}, poll, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		requireNoError(t, regular.ProcessPending(f.ctx, 50))
		if len(poll.queries) != 1 || f.order(t, current.ID).Status != string(domain.PendingReview) {
			t.Fatal("overdue attempts displaced the current payment")
		}

		requireCode(t, worker.ProcessExpired(f.ctx, 50), domain.CodeUnavailable)
		if len(remote.queries) != 50 || f.order(t, local.ID).Status != string(domain.Expired) {
			t.Fatal("unavailable attempts blocked expiry of the order without a payment")
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).WhereIn("order_id", overdue).
			WhereGT("next_action_at", time.Now().UTC()).Where(do.Payment{AttemptCount: 1}), 50)
		remote.queryErr = nil
		requireNoError(t, worker.ProcessExpired(f.ctx, 50))
		if len(remote.queries) != 51 || remote.queries[50] != remote.payment.Number ||
			f.order(t, overdue[50]).Status != string(domain.Expired) {
			t.Fatal("failed lookups were not rotated behind the next overdue payment")
		}
		assertRows(t, dao.Order.Ctx(f.ctx).WhereIn("id", overdue).Where(do.Order{Status: domain.PendingPayment}), 50)
	})
}

// TestExpiredPaymentRecovery verifies unpaid expiry, delayed success, uncertain closure and network failure with no user context.
func TestExpiredPaymentRecovery(t *testing.T) {
	for _, scenario := range []string{"no-attempt", "confirmed-closed", "already-paid", "paid-during-close", "query-unavailable", "close-unavailable", "close-still-uncertain", "provider-failed-close", "provider-failed-close-unavailable"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				o, err := f.orders.Place(f.ctx, f.selection("expiry-"+scenario))
				requireNoError(t, err)
				remote := &recoveryProvider{}
				if scenario != "no-attempt" {
					p, err := f.payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
					requireNoError(t, err)
					remote.payment = integration.PaymentResult{Number: p.Number, State: string(domain.Waiting), AmountFen: p.AmountFen}
					// The regular payment queue is deliberately not due: only the order-expiry scan can resolve this case.
					future := time.Now().UTC().Add(time.Hour)
					_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID}).Data(do.Payment{NextActionAt: &future}).Update()
					requireNoError(t, err)
				}
				switch scenario {
				case "already-paid":
					remote.payment.State = string(domain.Success)
					remote.payment.TransactionID = "gateway-" + remote.payment.Number
					remote.payment.PaidAt = time.Now().UTC()
				case "paid-during-close":
					remote.payDuringClose = true
				case "query-unavailable":
					remote.queryErr = domain.Unavailable(nil)
				case "close-unavailable":
					remote.closeErr = domain.Unavailable(nil)
				case "close-still-uncertain":
					remote.stillUncertain = true
				case "provider-failed-close":
					remote.payment.State = string(domain.Failed)
				case "provider-failed-close-unavailable":
					remote.payment.State = string(domain.Failed)
					remote.closeErr = domain.Unavailable(nil)
				}
				past := time.Now().UTC().Add(-time.Minute)
				_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: o.ID}).Data(do.Order{PaymentExpiresAt: &past}).Update()
				requireNoError(t, err)
				isolateRecoveryQueues(t, f, o.ID, 0)
				actor := &systemOnlyAccess{}
				worker, err := payservice.New(actor, remote, orderactivity.New(), payservice.Config{})
				requireNoError(t, err)
				err = worker.ProcessExpired(f.ctx, 10)
				if scenario == "query-unavailable" || scenario == "close-unavailable" {
					requireCode(t, err, domain.CodeUnavailable)
				} else {
					requireNoError(t, err)
				}
				if actor.calls != 0 {
					t.Fatal("system expiry looked up a user identity")
				}
				o = f.order(t, o.ID)
				switch scenario {
				case "no-attempt", "confirmed-closed", "provider-failed-close", "provider-failed-close-unavailable":
					if o.Status != string(domain.Expired) || o.PaidAt != 0 {
						t.Fatalf("confirmed unpaid order did not expire: %+v", o)
					}
					event := do.OrderEvent{OrderId: o.ID, EventKey: "payment_expired", EventType: domain.EventPaymentExpired, ToStatus: domain.Expired, ActorType: domain.ActorSystem}
					assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(event), 1)
					requireNoError(t, worker.ProcessExpired(f.ctx, 10))
					assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(event), 1)
				case "already-paid", "paid-during-close":
					if o.Status != string(domain.PendingReview) || o.PaidAmountFen != 2700 || o.PaidAt == 0 {
						t.Fatalf("late successful payment was cancelled: %+v", o)
					}
					assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventKey: "payment_expired"}), 0)
				default:
					if o.Status != string(domain.PendingPayment) || o.PaidAt != 0 {
						t.Fatalf("uncertain remote outcome fabricated cancellation/payment: %+v", o)
					}
					assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventKey: "payment_expired"}), 0)
				}
				if scenario == "no-attempt" && (len(remote.queries) != 0 || len(remote.closes) != 0) {
					t.Fatal("expiry without a payment attempt fabricated a provider operation")
				}
				if scenario == "already-paid" && len(remote.closes) != 0 {
					t.Fatal("known successful payment was sent to close")
				}
				if scenario == "provider-failed-close-unavailable" {
					assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID, Status: domain.Failed}), 1)
					if len(remote.closes) != 0 {
						t.Fatal("verified terminal failure unnecessarily issued an external close")
					}
				}
			})
		})
	}
}

// TestFailedPaymentAllowsNewMerchantNumber preserves the gateway terminal failure and starts a genuinely new attempt on explicit retry.
func TestFailedPaymentAllowsNewMerchantNumber(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		order, err := f.orders.Place(f.ctx, f.selection("provider-payerror"))
		requireNoError(t, err)
		original, err := f.payments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		past := time.Now().UTC().Add(-time.Minute)
		_, err = dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: original.ID}).Data(do.Payment{NextActionAt: &past}).Update()
		requireNoError(t, err)
		isolateRecoveryQueues(t, f, order.ID, 0)
		remote := &recoveryProvider{payment: integration.PaymentResult{Number: original.Number, State: string(domain.Failed), AmountFen: original.AmountFen}}
		actor := &systemOnlyAccess{}
		worker, err := payservice.New(actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		requireNoError(t, worker.ProcessPending(f.ctx, 10))
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID, Status: domain.Failed}), 1)
		if actual := f.order(t, order.ID); actual.Status != string(domain.PendingPayment) || actual.PaidAt != 0 {
			t.Fatalf("PAYERROR invented commercial cancellation or payment: %+v", actual)
		}
		again, err := f.payments.Create(f.ctx, order.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		if again.ID == original.ID || again.Number == original.Number || actor.calls != 0 {
			t.Fatalf("terminal failed payment did not preserve history and allocate a new attempt: %+v %+v", original, again)
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 2)
	})
}

// makeUndispatchedShipment records the exact crash point after local claim but before SF creation, with real order prerequisites.
func makeUndispatchedShipment(t *testing.T, f *transactionFixture, state domain.Status) entity.Shipment {
	t.Helper()
	o, _, _ := f.placeAndPay(t, "shipment-crash")
	requireNoError(t, f.orders.Review(f.ctx, o.ID, o.Version, true, "approved"))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Assign(f.ctx, o.ID, o.Version, f.factoryID, "assigned"))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.Producing)))
	o = f.order(t, o.ID)
	requireNoError(t, f.orders.Progress(f.ctx, o.ID, o.Version, string(domain.PendingShipment)))
	start := time.Now().UTC().Add(time.Hour)
	number, err := domain.Number("F")
	requireNoError(t, err)
	id, err := dao.Shipment.Ctx(f.ctx).Data(do.Shipment{OrderId: o.ID, FactoryId: f.factoryID, RequestNo: number, AttemptNo: 1, CarrierProduct: "2", SenderSnapshot: `{"name":"frozen-factory","phone":"13900000001","province":"广东省","city":"深圳市","address":"original factory"}`, ReceiverSnapshot: `{"name":"frozen-customer","phone":"13800000001","province":"广东省","city":"深圳市","address":"original recipient"}`, PackageSnapshot: `{"weightKg":"0.125","parcelQty":1,"cargoName":"original parcel"}`, PickupStartAt: &start, Status: state}).InsertAndGetId()
	requireNoError(t, err)
	var row *entity.Shipment
	requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: id}).Scan(&row))
	if row == nil {
		t.Fatal("missing persisted crash-boundary shipment")
	}
	return *row
}

// TestShipmentCrashRecovery resends only an explicitly unaccepted original request and never needs a platform session.
func TestShipmentCrashRecovery(t *testing.T) {
	for _, scenario := range []string{"created-unaccepted", "unknown-unaccepted", "already-accepted", "uncertain-error", "still-unknown"} {
		t.Run(scenario, func(t *testing.T) {
			withTransaction(t, func(t *testing.T, f *transactionFixture) {
				state := domain.Unknown
				if scenario == "created-unaccepted" {
					state = domain.Created
				}
				original := makeUndispatchedShipment(t, f, state)
				remote := &recoveryProvider{shipment: integration.ShipmentResult{Number: original.RequestNo, State: string(domain.Failed)}}
				switch scenario {
				case "already-accepted":
					remote.shipment.State = string(domain.Ordered)
					remote.shipment.TrackingNo = "SF-existing-waybill"
				case "uncertain-error":
					remote.shipmentErr = domain.Unavailable(nil)
				case "still-unknown":
					remote.shipment.State = string(domain.Unknown)
				}
				isolateRecoveryQueues(t, f, original.OrderId, original.Id)
				actor := &systemOnlyAccess{}
				workerOrders, err := ordering.New(actor, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
				requireNoError(t, err)
				worker, err := logistics.New(actor, workerOrders, remote)
				requireNoError(t, err)
				err = worker.ProcessPending(f.ctx, 10)
				if scenario == "uncertain-error" {
					requireCode(t, err, domain.CodeUnavailable)
				} else {
					requireNoError(t, err)
				}
				if actor.calls != 0 {
					t.Fatal("system logistics recovery called a route-scoped user lookup")
				}
				if len(remote.shipmentQueries) != 1 || remote.shipmentQueries[0] != original.RequestNo {
					t.Fatalf("recovery did not query the original request first: %+v", remote.shipmentQueries)
				}
				var current *entity.Shipment
				requireNoError(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{Id: original.Id}).Scan(&current))
				if current == nil || current.RequestNo != original.RequestNo || current.AttemptNo != 1 {
					t.Fatalf("recovery changed the original carrier idempotency identity: %+v", current)
				}
				assertRows(t, dao.Shipment.Ctx(f.ctx).Where(do.Shipment{OrderId: original.OrderId}), 1)
				if scenario == "created-unaccepted" || scenario == "unknown-unaccepted" {
					if len(remote.created) != 1 || current.Status != string(domain.Ordered) || current.TrackingNo == "" {
						t.Fatalf("confirmed unaccepted request was not dispatched: row=%+v creates=%d", current, len(remote.created))
					}
					created := remote.created[0]
					if created.Number != original.RequestNo || string(created.Sender) != original.SenderSnapshot || string(created.Receiver) != original.ReceiverSnapshot || string(created.Package) != original.PackageSnapshot || !created.PickupStart.Equal(*original.PickupStartAt) {
						t.Fatalf("recovery rebuilt immutable shipment facts: %+v", created)
					}
				} else if len(remote.created) != 0 {
					t.Fatal("accepted or uncertain request was dispatched again")
				}
				if scenario == "uncertain-error" || scenario == "still-unknown" {
					if current.Status != string(domain.Unknown) || current.TrackingNo != "" {
						t.Fatalf("unknown request fabricated facts or released its active identity: %+v", current)
					}
				}
				if !json.Valid([]byte(current.SenderSnapshot)) || !json.Valid([]byte(current.PackageSnapshot)) {
					t.Fatal("persisted recovery snapshots are not valid immutable JSON")
				}
			})
		})
	}
}
