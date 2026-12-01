// This file proves native GoFrame request binding rejects missing content and attachment-only bodies on all message creation routes.

package support

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"github.com/gogf/gf/v2/net/ghttp"
	service "lina-plugin-l3dp/backend/internal/service/support"
	"net/http/httptest"
	"strings"
	"testing"
)

type textRoutes struct {
	service.Service
	calls int
	got   service.MessageInput
}

func (s *textRoutes) CustomerSend(_ context.Context, _ int64, in service.MessageInput) (int64, error) {
	s.calls++
	s.got = in
	return 17, nil
}
func (s *textRoutes) PlatformSend(_ context.Context, id int64, in service.MessageInput) (int64, error) {
	return s.CustomerSend(nil, id, in)
}
func (s *textRoutes) Create(_ context.Context, in service.CreateInput) (int64, error) {
	return s.CustomerSend(nil, 0, in.MessageInput)
}

// TestTextOnlyMessageRouteBinding verifies actual embedded DTO validation, rather than a test-only HTTP parser.
func TestTextOnlyMessageRouteBinding(t *testing.T) {
	svc := &textRoutes{}
	controller, err := NewV1(svc)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("support-text-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteJsonExit(map[string]string{"error": "invalid request"})
			}
			if out := r.GetHandlerResponse(); out != nil {
				r.Response.WriteJsonExit(out)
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
	for _, endpoint := range []string{"/customer/tickets", "/customer/tickets/17/messages", "/platform/tickets/17/messages"} {
		for _, payload := range []string{`{"clientMessageKey":"empty","kind":"consultation","title":"问题"}`, `{"content":"","clientMessageKey":"blank","kind":"consultation","title":"问题"}`, `{"attachmentFileId":"placeholder","clientMessageKey":"attachment-only","kind":"consultation","title":"问题"}`} {
			before := svc.calls
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/x/l3dp/api/v1"+endpoint, strings.NewReader(payload)).WithContext(t.Context())
			req.Header.Set("Content-Type", "application/json")
			server.ServeHTTP(rec, req)
			var failure map[string]json.RawMessage
			if err = json.Unmarshal(rec.Body.Bytes(), &failure); err != nil {
				t.Fatal(err)
			}
			if svc.calls != before || len(failure["error"]) == 0 {
				t.Fatalf("non-text payload reached service %s %s %s", endpoint, payload, rec.Body.String())
			}
		}
		before := svc.calls
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/x/l3dp/api/v1"+endpoint, strings.NewReader(`{"content":"纯文字消息","clientMessageKey":"text","kind":"consultation","title":"问题"}`)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		server.ServeHTTP(rec, req)
		if svc.calls != before+1 || svc.got.Content != "纯文字消息" || svc.got.ClientMessageKey != "text" {
			t.Fatalf("text binding failed %s %s", endpoint, rec.Body.String())
		}
	}
}
