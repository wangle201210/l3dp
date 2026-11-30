// This file verifies generated support route metadata binds and dispatches through GoFrame.

package support

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// routeService overrides only the route exercised by this smoke test.
type routeService struct{ service.Service }

func (routeService) CustomerTicket(ctx context.Context, id int64) (service.Detail, error) {
	return service.Detail{Ticket: service.Ticket{ID: id, Status: service.Open}, MessagePage: service.MessagePage{Messages: []service.Message{}}}, nil
}

// TestRouteBinding detects invalid DTO tags, method duplication and constructor regression.
func TestRouteBinding(t *testing.T) {
	if _, err := NewV1(nil); err == nil {
		t.Fatal("missing service dependency accepted")
	}
	controller, err := NewV1(routeService{})
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("support-routes-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(g *ghttp.RouterGroup) {
		g.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteJsonExit(map[string]string{"error": "request failed"})
			}
			if r.GetHandlerResponse() != nil {
				r.Response.WriteJsonExit(r.GetHandlerResponse())
			}
		})
		g.Bind(controller)
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest("GET", "/x/l3dp/api/v1/customer/tickets/17", nil).WithContext(t.Context()))
	if recorder.Code != 200 {
		t.Fatalf("route returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var response service.Detail
	if err = json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err, recorder.Body.String())
	}
	if response.Ticket.ID != 17 || response.Ticket.Status != service.Open {
		t.Fatalf("unexpected detail: %+v", response)
	}
}
