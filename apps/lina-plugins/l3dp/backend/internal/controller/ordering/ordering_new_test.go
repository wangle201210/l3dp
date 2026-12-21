// This file binds native generated order routes and proves GET array/millisecond decoding plus binary export metadata.

package ordering

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/plugin/capability/storagecap"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// routeOrders supplies only the HTTP-facing contracts under test; authorization itself is covered by real service rollback tests.
type routeOrders struct {
	service.Service
	query     service.Query
	decisions []bool
	quotes    []int64
	estimates []estimateWrite
}

// Review records every decision reaching the owner, including unintended rejections.
func (s *routeOrders) Review(_ context.Context, _ int64, _ int, approved bool, _ string) error {
	s.decisions = append(s.decisions, approved)
	return nil
}

func (s *routeOrders) List(_ context.Context, q service.Query, _ service.View) (service.Page, error) {
	s.query = q
	return service.Page{Items: []service.Order{}, StatusCounts: []service.StatusCount{{Status: "pending_review", Count: 1}}, FilteredTotal: 1}, nil
}
func (s *routeOrders) Export(_ context.Context, q service.Query) (service.ExportFile, error) {
	s.query = q
	return service.ExportFile{Filename: "orders.csv", ContentType: "text/csv; charset=utf-8", Bytes: []byte("订单号,金额\nO1,1.23\n")}, nil
}

type routeStorage struct{ storagecap.Service }

// newOrderRouteServer binds the production controller and scopes its lifetime to one test.
func newOrderRouteServer(t *testing.T) (*ghttp.Server, *routeOrders) {
	t.Helper()
	owner := &routeOrders{}
	controller, err := NewV1(owner, routeStorage{}, struct{ painting.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("ordering-route-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteJsonExit(map[string]string{"error": r.GetError().Error()})
			}
			if response := r.GetHandlerResponse(); response != nil {
				r.Response.WriteJsonExit(response)
			}
		})
		group.Bind(controller)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	return server, owner
}

// TestReviewRequiresBooleanDecision rejects malformed requests before a note can trigger a refund.
func TestReviewRequiresBooleanDecision(t *testing.T) {
	server, owner := newOrderRouteServer(t)
	for _, decision := range []string{"", "null", "0", "1", `"false"`, `"true"`, `"reject"`, "[]", "{}", "false", "true"} {
		body := `{"version":1,"note":"审图意见"`
		if decision != "" {
			body += `,"approved":` + decision
		}
		req := httptest.NewRequest("PUT", "/x/platform/orders/7/review", strings.NewReader(body+"}")).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		owner.decisions = nil
		server.ServeHTTP(response, req)
		if decision != "true" && decision != "false" {
			if len(owner.decisions) != 0 || !strings.Contains(response.Body.String(), `"error"`) {
				t.Errorf("invalid approved=%q reached review: decisions=%v response=%s", decision, owner.decisions, response.Body.String())
			}
		} else if len(owner.decisions) != 1 || owner.decisions[0] != (decision == "true") || response.Body.String() != "{}" {
			t.Errorf("valid approved=%q lost: decisions=%v response=%s", decision, owner.decisions, response.Body.String())
		}
	}
}

// TestOrderRouteBinding proves static export routing wins over numeric detail paths and native GoFrame preserves bracket arrays.
func TestOrderRouteBinding(t *testing.T) {
	server, owner := newOrderRouteServer(t)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/platform/orders?createdFrom=1795996800123&createdTo=1796083200124&factoryId=7&customerId=8&processCodes[]=fdm&processCodes[]=sla", nil).WithContext(t.Context()))
	if response.Code != 200 {
		t.Fatalf("list route: %d %s", response.Code, response.Body.String())
	}
	var page service.Page
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if owner.query.CreatedFrom != 1795996800123 || owner.query.CreatedTo != 1796083200124 || owner.query.FactoryID != 7 || owner.query.CustomerID != 8 || len(owner.query.ProcessCodes) != 2 || page.FilteredTotal != 1 {
		t.Fatalf("GET filters or scoped counts lost: %+v %+v", owner.query, page)
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/platform/orders/export?processCodes[]=fdm", nil).WithContext(t.Context()))
	if response.Code != 200 || response.Header().Get("Content-Type") != "text/csv; charset=utf-8" || response.Header().Get("Content-Disposition") != `attachment; filename="orders.csv"` || response.Body.String() != "订单号,金额\nO1,1.23\n" {
		t.Fatalf("binary export route: %d %+v %s", response.Code, response.Header(), response.Body.String())
	}
	field, _ := reflect.TypeFor[v1.ExportReq]().FieldByName("Meta")
	if field.Tag.Get("permission") != "l3dp:orders:export" {
		t.Fatal("export route missing its own declared permission")
	}
}

// QuotePainting records accepted amounts without requiring an external payment provider.
func (s *routeOrders) QuotePainting(_ context.Context, _ int64, _ int, amount int64) error {
	s.quotes = append(s.quotes, amount)
	return nil
}

// TestPaintingQuoteRoute accepts the initial zero version and rejects malformed money.
func TestPaintingQuoteRoute(t *testing.T) {
	server, owner := newOrderRouteServer(t)
	for _, body := range []string{`{"amountFen":400}`, `{"version":0,"amountFen":5.8}`, `{"version":0,"amountFen":-5}`, `{"version":0,"amountFen":2300}`} {
		req := httptest.NewRequest("PUT", "/x/platform/orders/7/painting-quote", strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		server.ServeHTTP(httptest.NewRecorder(), req)
	}
	if !reflect.DeepEqual(owner.quotes, []int64{2300}) {
		t.Fatalf("accepted quotes %v", owner.quotes)
	}
}

// estimateWrite captures every call, including writes redirected to an unexpected order.
type estimateWrite struct {
	id      int64
	version int
	at      int64
}

// SetExpectedShipment records exact timestamp values forwarded by the bound HTTP route.
func (s *routeOrders) SetExpectedShipment(_ context.Context, id int64, version int, at int64) error {
	s.estimates = append(s.estimates, estimateWrite{id, version, at})
	return nil
}

// TestExpectedShipmentBinding guards against accidental clears when a field is missing or malformed.
func TestExpectedShipmentBinding(t *testing.T) {
	server, owner := newOrderRouteServer(t)
	for _, body := range []string{`{}`, `{"version":0}`, `{"expectedShipAt":0}`, `{"version":0,"expectedShipAt":null}`, `{"version":0,"expectedShipAt":"0"}`, `{"version":0,"expectedShipAt":0.5}`, `{"version":0,"expectedShipAt":1798297200000}`, `{"version":0,"expectedShipAt":0}`} {
		req := httptest.NewRequest("PUT", "/x/platform/orders/7/expected-shipment", strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		server.ServeHTTP(httptest.NewRecorder(), req)
	}
	if !reflect.DeepEqual(owner.estimates, []estimateWrite{{7, 0, 1798297200000}, {7, 0, 0}}) {
		t.Fatal("unexpected estimate writes", owner.estimates)
	}
}

// TestExpectedShipmentRouteID prevents body or query parameters from redirecting a versioned edit.
func TestExpectedShipmentRouteID(t *testing.T) {
	server, owner := newOrderRouteServer(t)
	for _, input := range []struct{ path, body string }{
		{"/7/expected-shipment?id=8", `{"version":0,"expectedShipAt":0}`},
		{"/7/expected-shipment", `{"id":8,"version":0,"expectedShipAt":1798297200000}`},
		{"/invalid/expected-shipment?id=7", `{"version":0,"expectedShipAt":0}`},
	} {
		req := httptest.NewRequest("PUT", "/x/platform/orders"+input.path, strings.NewReader(input.body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		if len(owner.estimates) != 0 || !strings.Contains(response.Body.String(), `"error"`) {
			t.Errorf("invalid order target accepted: %+v writes=%+v response=%s", input, owner.estimates, response.Body.String())
		}
	}
}
