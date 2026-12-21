// This file binds real GoFrame routes to check cookie delivery, callback propagation and the anonymous H5 entry.
package wxauth

import (
	"context"
	"crypto/rand"
	"github.com/gogf/gf/v2/net/ghttp"
	assets "lina-plugin-l3dp"
	h5ctrl "lina-plugin-l3dp/backend/internal/controller/h5"
	service "lina-plugin-l3dp/backend/internal/service/wxauth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type routeOAuth struct {
	service.Service
	code, state, cookie string
	calls               int
}

func (s *routeOAuth) Authorize(_ context.Context, shop string, _ string) (service.Authorization, error) {
	if shop != "SHOP_1" {
		return service.Authorization{}, nil
	}
	return service.Authorization{URL: "https://open.weixin.qq.com/connect/oauth2/authorize?state=server-state", Cookie: &http.Cookie{Name: service.StateCookieName, Value: "signed-state", Path: "/x/l3dp/api/v1/auth/wechat", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}}, nil
}
func (s *routeOAuth) ClearCookie(context.Context) *http.Cookie {
	return &http.Cookie{Name: service.StateCookieName, MaxAge: -1, Path: "/x/l3dp/api/v1/auth/wechat"}
}
func (s *routeOAuth) Callback(_ context.Context, code, state, cookie string) (service.CallbackResult, error) {
	s.code, s.state, s.cookie = code, state, cookie
	s.calls++
	return service.CallbackResult{URL: "/x/l3dp/h5?handoff=elh_owner&shopCode=SHOP_1#/"}, nil
}

// TestOAuthTypedRouteBinding checks the exact public paths without bypassing service-level CSRF tests.
func TestOAuthTypedRouteBinding(t *testing.T) {
	owner := &routeOAuth{}
	login, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	landing, err := h5ctrl.NewV1(assets.EmbeddedFiles, "https://print.example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("h5-oauth-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp", func(group *ghttp.RouterGroup) {
		group.Bind(landing)
		group.Group("/api/v1", func(g *ghttp.RouterGroup) { g.Bind(login) })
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
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/api/v1/auth/wechat/authorize?shopCode=SHOP_1", nil).WithContext(t.Context()))
	cookies := response.Result().Cookies()
	if response.Code != http.StatusFound || response.Header().Get("Location") != "https://open.weixin.qq.com/connect/oauth2/authorize?state=server-state" || len(cookies) != 1 || cookies[0].Value != "signed-state" || !cookies[0].HttpOnly || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("authorization response %d %v", response.Code, response.Header())
	}
	response = httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/x/l3dp/api/v1/auth/wechat/callback?code=official-code&state=server-state", nil).WithContext(t.Context())
	request.AddCookie(cookies[0])
	server.ServeHTTP(response, request)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/x/l3dp/h5?handoff=elh_owner&shopCode=SHOP_1#/" || owner.code != "official-code" || owner.state != "server-state" || owner.cookie != "signed-state" || owner.calls != 1 || len(response.Result().Cookies()) != 1 || response.Result().Cookies()[0].MaxAge != -1 || response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("callback response %d %+v %v", response.Code, owner, response.Header())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/h5?shopCode=SHOP_1&redirect=https://evil.invalid", nil).WithContext(t.Context()))
	if response.Code != http.StatusOK || response.Header().Get("Location") != "" || !strings.Contains(response.Body.String(), `<div id="app">`) || strings.Contains(response.Body.String(), "evil.invalid") {
		t.Fatalf("unsafe stable landing %d %v", response.Code, response.Header())
	}
	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/api/v1/auth/wechat/callback?code=official-code&state=server-state", nil).WithContext(t.Context()))
	if owner.calls != 1 || response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/x/l3dp/h5?authError=wechat_login_failed#/" {
		t.Fatal("missing browser cookie did not return a safe browser failure")
	}
	for _, endpoint := range []string{"/x/l3dp/api/v1/auth/wechat", "/x/l3dp/api/v1/auth/wechat/accounts"} {
		response = httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest("POST", endpoint, nil).WithContext(t.Context()))
		if response.Code != http.StatusNotFound {
			t.Fatalf("obsolete login endpoint %s remains %d", endpoint, response.Code)
		}
	}
}

func (s *routeOAuth) FailureURL(context.Context, error) (string, error) {
	return "/x/l3dp/h5?authError=wechat_login_failed#/", nil
}
