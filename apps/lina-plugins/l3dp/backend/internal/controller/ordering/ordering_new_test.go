// This file binds native generated order routes and proves GET array/millisecond decoding plus binary export metadata.

package ordering

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/plugin/capability/storagecap"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// routeOrders supplies only the HTTP-facing contracts under test; authorization itself is covered by real service rollback tests.
type routeOrders struct {
	service.Service
	query service.Query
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

// TestOrderRouteBinding proves static export routing wins over numeric detail paths and native GoFrame preserves bracket arrays.
func TestOrderRouteBinding(t *testing.T) {
	owner := &routeOrders{}
	controller, err := NewV1(owner, routeStorage{})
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
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/platform/orders?createdFrom=1795996800123&createdTo=1796083200124&factoryId=7&customerId=8&processCodes[]=fdm&processCodes[]=sla", nil).WithContext(t.Context()))
	if response.Code != 200 {
		t.Fatalf("list route: %d %s", response.Code, response.Body.String())
	}
	var page service.Page
	if err = json.Unmarshal(response.Body.Bytes(), &page); err != nil {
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
