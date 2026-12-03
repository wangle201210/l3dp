// This file checks the actual SF form protocol, two-level error handling and route-based shipment facts.

package protocol

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestSFDigest fixes the simple-MD5 wire vector independently of form escaping and implementation helpers.
func TestSFDigest(t *testing.T) {
	data := `{"orderId":"SHIP0001","cargo":"3D 打印 & + ~ *"}`
	if got := sfDigest(data, "1796266500000", "fixture-secret"); got != "PLWcVu6IeRutjogS9vjCCg==" {
		t.Fatalf("simple-MD5 digest changed: %q", got)
	}
}

// TestSFPickupAndPaymentOptions preserves declared pickup windows and rejects contradictory carrier billing before HTTP.
func TestSFPickupAndPaymentOptions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		method   int
		card     string
		withEnd  bool
		accepted bool
	}{
		{"shipper-cash", 1, "", false, true},
		{"shipper-monthly", 1, "fixture-card", true, true},
		{"receiver-cash", 2, "", true, true},
		{"third-party-monthly", 3, "fixture-card", false, true},
		{"receiver-cannot-use-monthly", 2, "fixture-card", false, false},
		{"third-party-needs-monthly", 3, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProviderFixture(t)
			f.config.SF.PayMethod, f.config.SF.MonthlyCard = tc.method, tc.card
			calls := 0
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if err := r.ParseForm(); err != nil {
					t.Error(err)
					return
				}
				var request struct {
					Method int    `json:"payMethod"`
					Card   string `json:"monthlyCard"`
					Extra  []struct {
						Name  string `json:"attrName"`
						Value string `json:"attrVal"`
					} `json:"extraInfoList"`
				}
				if err := json.Unmarshal([]byte(r.Form.Get("msgData")), &request); err != nil {
					t.Error(err)
					return
				}
				if request.Method != tc.method || request.Card != tc.card {
					t.Error("carrier billing changed")
				}
				if tc.withEnd {
					if len(request.Extra) != 1 || request.Extra[0].Name != "pickupAppointEndTime" || request.Extra[0].Value != "2026-12-03 11:00:00" {
						t.Error("pickup end window was lost")
					}
				} else if len(request.Extra) != 0 {
					t.Error("unspecified pickup end was invented")
				}
				writeJSON(t, w, map[string]any{"apiResultCode": "A1000", "apiResultData": map[string]any{"success": true, "errorCode": "S0000", "msgData": map[string]any{"orderId": "SHIP0001", "filterResult": 2, "waybillNoInfoList": []map[string]any{{"waybillType": 1, "waybillNo": "SF1234567890"}}}}})
			})
			in := ShipmentRequest{Number: "SHIP0001", Product: "2", Sender: json.RawMessage(`{"name":"factory","phone":"13800000000","province":"广东省","city":"深圳市","address":"测试路1号"}`), Receiver: json.RawMessage(`{"name":"customer","phone":"13900000000","province":"广东省","city":"深圳市","address":"测试路2号"}`), Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"3D打印制品"}`), PickupStart: time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)}
			if tc.withEnd {
				in.PickupEnd = in.PickupStart.Add(2 * time.Hour)
			}
			result, err := c.CreateShipment(t.Context(), in)
			if tc.accepted {
				if err != nil || result.State != "ordered" || calls != 1 {
					t.Fatalf("valid carrier options rejected: %+v %v calls=%d", result, err, calls)
				}
			} else if err == nil || calls != 0 {
				t.Fatalf("invalid carrier options reached SF: err=%v calls=%d", err, calls)
			}
		})
	}
}

// TestSFReceivedRouteRecognizesPickup keeps the original published route code while advancing actual pickup only.
func TestSFReceivedRouteRecognizesPickup(t *testing.T) {
	body := []byte(`{"routeResps":[{"mailNo":"SF1234567890","routes":[{"acceptTime":"2026-12-03 10:00:00","opCode":"54","remark":"已收取快件"}]}]}`)
	result, err := sfRouteResult(ShipmentResult{Number: "SHIP0001", TrackingNo: "SF1234567890"}, body)
	if err != nil || result.State != "picked_up" || len(result.Events) != 1 || result.Events[0].Code != "54" || result.Events[0].Type != "picked_up" || result.PickedUpAt.IsZero() || !result.DeliveredAt.IsZero() {
		t.Fatalf("published received route was not pickup only: %+v %v", result, err)
	}
}

// TestSFOrderNumberRouteIdentity covers actual sandbox order-based responses without accepting uncorrelated routes.
func TestSFOrderNumberRouteIdentity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		identity string
		accepted bool
	}{
		{"sandbox-order-only", `"mailNo":null,"orderId":"SHIP0001"`, true},
		{"waybill-only", `"mailNo":"SF1234567890"`, true},
		{"both-match", `"mailNo":"SF1234567890","orderId":"SHIP0001"`, true},
		{"wrong-order", `"mailNo":null,"orderId":"OTHER"`, false},
		{"conflicting-order", `"mailNo":"SF1234567890","orderId":"OTHER"`, false},
		{"conflicting-waybill", `"mailNo":"SF-other","orderId":"SHIP0001"`, false},
		{"missing-identities", `"mailNo":null`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"routeResps":[{` + tc.identity + `,"routes":[{"acceptTime":"2026-12-03 10:00:00","opCode":"80","remark":"沙箱签收"}]}]}`)
			result, err := sfRouteResult(ShipmentResult{Number: "SHIP0001", TrackingNo: "SF1234567890"}, body)
			if tc.accepted {
				if err != nil || result.State != "delivered" || len(result.Events) != 1 || result.DeliveredAt.IsZero() {
					t.Fatalf("correlated route failed: %+v %v", result, err)
				}
				waybillBody := []byte(`{"routeResps":[{"mailNo":"SF1234567890","routes":[{"acceptTime":"2026-12-03 10:00:00","opCode":"80","remark":"沙箱签收"}]}]}`)
				byWaybill, err := sfRouteResult(ShipmentResult{Number: "SHIP0001", TrackingNo: "SF1234567890"}, waybillBody)
				if err != nil || result.Events[0].Key != byWaybill.Events[0].Key {
					t.Fatalf("same route identity changed its deduplication key: %v", err)
				}
			} else if err == nil {
				t.Fatal("uncorrelated route accepted")
			}
		})
	}
}

// TestSFQueryOnlyClassifiesExplicitAbsence permits original-key retry only for the official order-query 6150/8024 failures.
func TestSFQueryOnlyClassifiesExplicitAbsence(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		status   int
		outer    string
		business string
		absent   bool
	}{
		{"missing-order-string-code", 200, "A1000", `{"success":false,"errorCode":"6150","msgData":null}`, true},
		{"not-placed-numeric-code", 200, "A1000", `{"success":false,"errorCode":8024,"msgData":null}`, true},
		{"generic-no-information", 200, "A1000", `{"success":false,"errorCode":"8018","msgData":null}`, false},
		{"system-failure", 200, "A1000", `{"success":false,"errorCode":4001,"msgData":null}`, false},
		{"duplicate-create", 200, "A1000", `{"success":false,"errorCode":"8016","msgData":null}`, false},
		{"already-cancelled", 200, "A1000", `{"success":false,"errorCode":"8037","msgData":null}`, false},
		{"outer-auth-failure", 200, "A1001", `{"success":false,"errorCode":"8024","msgData":null}`, false},
		{"http-failure", 503, "A1000", `{"success":false,"errorCode":"8024","msgData":null}`, false},
		{"contradictory-success", 200, "A1000", `{"success":true,"errorCode":"8024","msgData":null}`, false},
		{"missing-success-flag", 200, "A1000", `{"errorCode":"8024","msgData":null}`, false},
		{"empty-data", 200, "A1000", `{"success":true,"errorCode":"S0000","msgData":null}`, false},
		{"accepted-without-waybill", 200, "A1000", `{"success":true,"errorCode":"S0000","msgData":{"orderId":"SHIP0001","filterResult":2}}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if err := r.ParseForm(); err != nil {
					t.Error(err)
				}
				if r.Form.Get("serviceCode") != string(sfSearch) || !strings.Contains(r.Form.Get("msgData"), `"orderId":"SHIP0001"`) {
					t.Errorf("absence classification must use the original order query: %v", r.Form)
				}
				w.WriteHeader(scenario.status)
				if _, err := fmt.Fprintf(w, `{"apiResultCode":%q,"apiResultData":%s}`, scenario.outer, scenario.business); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)
			client, err := New(Config{SF: SFConfig{PartnerID: "partner", Checkword: "secret", BaseURL: server.URL}}, server.Client(), newTestCache(), &testLock{})
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.QueryShipment(t.Context(), "SHIP0001")
			if scenario.absent {
				if err != nil || result.Number != "SHIP0001" || result.State != "failed" || result.TrackingNo != "" {
					t.Fatalf("explicit absence not projected under the original number: %+v %v", result, err)
				}
			} else if err == nil || result.State == "failed" {
				t.Fatalf("uncertain failure authorized retry: %+v %v", result, err)
			}
			if requests != 1 {
				t.Fatalf("query fabricated extra routes/create requests: %d", requests)
			}
		})
	}
}

// TestSFUnacceptedClassificationRejectsOtherServices prevents a create/cancel/routes error from releasing a request identity.
func TestSFUnacceptedClassificationRejectsOtherServices(t *testing.T) {
	for _, service := range []sfService{sfCreate, sfCancel, sfRoutes} {
		for _, code := range []string{"6150", "8024"} {
			_, err := sfBusinessData([]byte(`{"success":false,"errorCode":"`+code+`","msgData":null}`), service)
			if err == nil || errors.Is(err, errSFOrderNotAccepted) {
				t.Fatalf("service %s code %s incorrectly authorized create retry: %v", service, code, err)
			}
		}
	}
}

// TestSFQueryNetworkFailureStaysUnknown demonstrates transport errors never produce the explicit absence projection.
func TestSFQueryNetworkFailureStaysUnknown(t *testing.T) {
	client, err := New(Config{SF: SFConfig{PartnerID: "partner", Checkword: "secret", BaseURL: "http://127.0.0.1:1"}}, &http.Client{Timeout: time.Second}, newTestCache(), &testLock{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.QueryShipment(t.Context(), "SHIP0001")
	if err == nil || result.State == "failed" || result.Number != "" {
		t.Fatalf("network error fabricated absence: %+v %v", result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if result, err = client.QueryShipment(ctx, "SHIP0001"); err == nil || result.State == "failed" {
		t.Fatalf("cancelled query fabricated absence: %+v %v", result, err)
	}
}

// TestSFStandardProtocol validates signed creation, actual route events and explicit successful cancellation.
func TestSFStandardProtocol(t *testing.T) {
	f := newProviderFixture(t)
	counts := make(map[string]int)
	client := f.client(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
			return
		}
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.Form.Get("partnerID") != "partner" || len(r.Form.Get("requestID")) != 32 || len(r.Form.Get("timestamp")) != 13 {
			t.Errorf("invalid SF request metadata: %v", r.Form)
		}
		// The sandbox authenticates original UTF-8 bytes; form encoding is decoded once before this calculation.
		hash := md5.Sum([]byte(r.Form.Get("msgData") + r.Form.Get("timestamp") + "checkword-保密"))
		if r.Form.Get("msgDigest") != base64.StdEncoding.EncodeToString(hash[:]) {
			t.Error("invalid SF standard-service signature")
		}
		code := r.Form.Get("serviceCode")
		counts[code]++
		business := `{"success":true,"errorCode":"S0000","msgData":{"orderId":"SHIP0001","filterResult":2,"waybillNoInfoList":[{"waybillType":1,"waybillNo":"SF1234567890"}]}}`
		switch sfService(code) {
		case sfCreate:
			var request struct {
				Order    string      `json:"orderId"`
				Contacts []sfContact `json:"contactInfoList"`
				Weight   json.Number `json:"totalWeight"`
				Call     int         `json:"isDocall"`
				Pickup   string      `json:"sendStartTm"`
			}
			if json.Unmarshal([]byte(r.Form.Get("msgData")), &request) != nil || request.Order != "SHIP0001" || len(request.Contacts) != 2 || request.Contacts[0].Contact != "factory" || request.Contacts[1].Contact != "customer" || request.Weight != "0.125" || request.Call != 1 || request.Pickup != "2026-12-01 09:00:00" {
				t.Errorf("wrong real pickup request: %s", r.Form.Get("msgData"))
			}
		case sfSearch:
			if !strings.Contains(r.Form.Get("msgData"), `"orderId":"SHIP0001"`) {
				t.Error("wrong queried order")
			}
		case sfRoutes:
			var request struct {
				Type    int      `json:"trackingType"`
				Numbers []string `json:"trackingNumber"`
			}
			if json.Unmarshal([]byte(r.Form.Get("msgData")), &request) != nil || request.Type != 2 || len(request.Numbers) != 1 || request.Numbers[0] != "SHIP0001" {
				t.Error("wrong order-correlated routing query")
			}
			business = `{"success":true,"errorCode":"S0000","msgData":{"routeResps":[{"mailNo":"SF1234567890","routes":[{"acceptTime":"2026-12-02 18:30:00","acceptAddress":"深圳","opcode":"80","remark":"已签收"},{"acceptTime":"2026-12-01 09:30:00","acceptAddress":"工厂","opcode":"50","remark":"已揽收"}]}]}}`
		case sfCancel:
			if !strings.Contains(r.Form.Get("msgData"), `"dealType":2`) {
				t.Error("missing SF cancellation action")
			}
			business = `{"orderId":"SHIP0001","resStatus":2}`
		default:
			t.Errorf("unexpected SF service: %s", code)
		}
		outer, err := json.Marshal(struct {
			Code string `json:"apiResultCode"`
			Data string `json:"apiResultData"`
		}{"A1000", business})
		if err != nil {
			t.Error(err)
		}
		if _, err = w.Write(outer); err != nil {
			t.Error(err)
		}
	})
	request := ShipmentRequest{Number: "SHIP0001", Product: "2", Sender: json.RawMessage(`{"contactName":"factory","contactPhone":"13800000000","province":"广东省","city":"深圳市","district":"南山区","address":"工厂路1号"}`), Receiver: json.RawMessage(`{"receiverName":"customer","receiverPhone":"13900000000","province":"广东省","city":"深圳市","district":"福田区","address":"客户路2号"}`), Package: json.RawMessage(`{"weightKg":"0.125","parcelQty":1,"cargoName":"3D打印制品"}`), PickupStart: time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)}
	created, err := client.CreateShipment(t.Context(), request)
	if err != nil || created.TrackingNo != "SF1234567890" || created.State != "ordered" {
		t.Fatalf("real provider-created shipment: %+v %v", created, err)
	}
	queried, err := client.QueryShipment(t.Context(), "SHIP0001")
	if err != nil || queried.State != "delivered" || len(queried.Events) != 2 || queried.Events[0].Code != "50" || queried.Events[0].Type != "picked_up" || queried.Events[1].Type != "delivered" || queried.PickedUpAt.IsZero() || queried.DeliveredAt.IsZero() || queried.Events[0].Key == "" {
		t.Fatalf("actual routing: %+v %v", queried, err)
	}
	if counts[string(sfSearch)] != 1 || counts[string(sfRoutes)] != 1 {
		t.Fatalf("query uses exactly two provider calls: %+v", counts)
	}
	cancelled, err := client.CancelShipment(t.Context(), "SHIP0001")
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("cancelled: %+v %v", cancelled, err)
	}
	if _, err = client.VerifyShipment(t.Context(), make(http.Header), []byte(`{"mailno":"SF1234567890","opCode":"80"}`)); err == nil {
		t.Fatal("unsigned SF delivered push accepted")
	}
}

// TestSFRejectsUnconfirmedOperations prevents HTTP success, empty waybills or partial cancellation facts from fabricating success.
func TestSFRejectsUnconfirmedOperations(t *testing.T) {
	for _, business := range []string{
		`{"success":false,"errorCode":"8016","msgData":null}`,
		`{"success":true,"errorCode":"NOT_SUCCESS","msgData":{"orderId":"SHIP0001","resStatus":2}}`,
		`{"orderId":"another-order","resStatus":2}`,
		`{"orderId":"SHIP0001","resStatus":1}`,
		`{"orderId":"SHIP0001"}`,
	} {
		t.Run(business, func(t *testing.T) {
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, _ *http.Request) {
				if _, err := fmt.Fprintf(w, `{"apiResultCode":"A1000","apiResultData":%s}`, business); err != nil {
					t.Error(err)
				}
			})
			if _, err := client.CancelShipment(t.Context(), "SHIP0001"); err == nil {
				t.Fatal("unconfirmed cancellation accepted")
			}
		})
	}
	if _, err := sfShipment([]byte(`{"orderId":"SHIP0001","filterResult":2}`), "SHIP0001"); err == nil {
		t.Fatal("shipment without actual provider waybill accepted")
	}
	pending, err := sfShipment([]byte(`{"orderId":"SHIP0001","filterResult":1}`), "SHIP0001")
	if err != nil || pending.State != "waiting" || pending.TrackingNo != "" {
		t.Fatalf("manual screening must remain pending: %+v %v", pending, err)
	}
	if _, err = sfRouteResult(ShipmentResult{TrackingNo: "SF-expected"}, []byte(`{"routeResps":[{"mailNo":"SF-other","routes":[]}]}`)); err == nil {
		t.Fatal("another shipment's routes accepted")
	}
}

// TestBoundedTransportAndNoRetries demonstrates fail-closed upstream handling and one request per caller operation.
func TestBoundedTransportAndNoRetries(t *testing.T) {
	for _, scenario := range []string{"large-body", "http-error", "api-error", "business-error"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			calls := 0
			client := f.client(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				var body string
				switch scenario {
				case "large-body":
					body = strings.Repeat("x", 2*1024*1024+1)
				case "http-error":
					w.WriteHeader(http.StatusServiceUnavailable)
				case "api-error":
					body = `{"apiResultCode":"A1001","apiResultData":""}`
				case "business-error":
					body = `{"apiResultCode":"A1000","apiResultData":{"success":false,"errorCode":"8018","msgData":null}}`
				}
				if _, err := io.WriteString(w, body); err != nil {
					t.Error(err)
				}
			})
			if _, err := client.QueryShipment(t.Context(), "SHIP0001"); err == nil || calls != 1 {
				t.Fatalf("failed operation must not retry or fake success: %v calls=%d", err, calls)
			}
		})
	}
	client, err := New(Config{}, nil, newTestCache(), &testLock{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.QueryShipment(t.Context(), "SHIP0001"); err == nil {
		t.Fatal("missing SF credentials accepted")
	}
}
