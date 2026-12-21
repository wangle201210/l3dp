// This file verifies anonymous sharing against the real GoFrame body binding and public response schema.

package wxauth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-plugin-l3dp/backend/internal/service/integration"
	service "lina-plugin-l3dp/backend/internal/service/wxauth"
)

// routeShare has no identity services. A public request must never require a customer session.
type routeShare struct {
	service.Service
	pages []string
}

func (s *routeShare) ShareSignature(_ context.Context, page string) (integration.WechatAddressConfig, error) {
	s.pages = append(s.pages, page)
	return integration.WechatAddressConfig{AppID: "wx-public", Timestamp: 1700000000000, NonceStr: "nonce", Signature: "signature"}, nil
}

// TestShareSignatureRoute keeps sensitive page query data in the request body only.
func TestShareSignatureRoute(t *testing.T) {
	const (
		endpoint = "/x/l3dp/api/v1/auth/wechat/share-signatures"
		page     = "https://print.example.invalid/x/l3dp/h5?from=wx%2Btest&handoff=elh_test"
	)
	owner := &routeShare{}
	controller, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("wx-share-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(ghttp.MiddlewareHandlerResponse)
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
	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		r := httptest.NewRecorder()
		server.ServeHTTP(r, req)
		return r
	}
	post(endpoint+"?pageUrl=https://print.example.invalid/x/l3dp/h5", "{}")
	post(endpoint, `{"pageUrl":""}`)
	if len(owner.pages) != 0 {
		t.Fatal("accepted missing page URL or query fallback")
	}
	result := post(endpoint, `{"pageUrl":"`+page+`"}`)
	if result.Code != http.StatusOK || result.Header().Get("Cache-Control") != "no-store" || len(owner.pages) != 1 || owner.pages[0] != page {
		t.Fatalf("unexpected signature binding: %v %v %s", owner.pages, result.Header(), result.Body.String())
	}
	var response struct {
		Data map[string]any `json:"data"`
	}
	if err = json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	fields := response.Data
	if len(fields) != 4 || fields["appId"] != "wx-public" || fields["timestamp"] != float64(1700000000000) || fields["nonceStr"] != "nonce" || fields["signature"] != "signature" || strings.Contains(result.Body.String(), "elh_test") {
		t.Fatalf("invalid JS-SDK response: %s", result.Body.String())
	}
}
