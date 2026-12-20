// This file verifies generated support route metadata binds and dispatches through GoFrame.

package support

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// routeService overrides only the route exercised by this smoke test.
type routeService struct{ service.Service }

func (routeService) CustomerTicket(ctx context.Context, id int64) (service.Detail, error) {
	return service.Detail{Ticket: service.Ticket{ID: id, Status: service.Open}, MessagePage: service.MessagePage{Messages: []service.Message{}}}, nil
}

// UnreadTicket distinguishes the static summary route from the ticket ID route.
func (routeService) UnreadTicket(_ context.Context, ids ...int64) (service.AttentionSummary, error) {
	if len(ids) != 2 || ids[0] != 17 || ids[1] != 19 {
		return service.AttentionSummary{}, domain.Invalid()
	}
	return service.AttentionSummary{Attention: service.Attention{TicketID: 17, MessageID: 83}, Unread: map[int64]int64{19: 82}}, nil
}

// MarkTicketRead requires both path and body values to reach the service.
func (routeService) MarkTicketRead(_ context.Context, id, message int64) error {
	if id != 17 || message != 83 {
		return domain.Invalid()
	}
	return nil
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

	recorder = httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest("GET", "/x/l3dp/api/v1/platform/tickets/unread?ids[]=17&ids[]=19", nil).WithContext(t.Context()))
	var latest service.AttentionSummary
	if err = json.Unmarshal(recorder.Body.Bytes(), &latest); err != nil || latest.TicketID != 17 || latest.MessageID != 83 || latest.Unread[19] != 82 {
		t.Fatalf("unread route: %s %v", recorder.Body, err)
	}
	recorder = httptest.NewRecorder()
	req := httptest.NewRequest("PUT", "/x/l3dp/api/v1/platform/tickets/17/read", strings.NewReader(`{"messageId":83}`)).WithContext(t.Context())
	req.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(recorder, req)
	if strings.TrimSpace(recorder.Body.String()) != "{}" {
		t.Fatalf("read route: %s", recorder.Body)
	}
}
