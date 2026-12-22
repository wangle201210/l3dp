// This file verifies typed factory suggestions bind with the declared factory-read metadata and bounded DTO.

package catalog

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
)

type suggestionRoutes struct {
	service.Service
	shops []service.ShopInput
}

// SaveShop records the exact commercial values that would be persisted.
func (s *suggestionRoutes) SaveShop(_ context.Context, _ int64, in service.ShopInput) (int64, error) {
	s.shops = append(s.shops, in)
	return 1, nil
}

func (suggestionRoutes) SuggestFactories(_ context.Context, id int64) (service.FactorySuggestions, error) {
	return service.FactorySuggestions{OrderID: id, RequiredProcessCodes: []string{"FDM"}, Candidates: []service.FactoryCandidate{}, Reason: service.SuggestionNoMatch}, nil
}

type routeCodes struct{ shopcode.Service }

// TestFactorySuggestionRouteBinding ensures the shared host Permission middleware can recognize typed permission tags.
func TestFactorySuggestionRouteBinding(t *testing.T) {
	meta, ok := reflect.TypeFor[v1.FactorySuggestionsReq]().FieldByName("Meta")
	if !ok || meta.Tag.Get("permission") != "l3dp:factories:read" {
		t.Fatal("factory-read permission metadata missing")
	}
	server, _ := newCatalogRouteServer(t)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/api/v1/platform/orders/17/factory-suggestions", nil).WithContext(t.Context()))
	var out service.FactorySuggestions
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil || response.Code != 200 || out.OrderID != 17 || out.Reason != service.SuggestionNoMatch {
		t.Fatalf("factory suggestions route failed: %d %s %v", response.Code, response.Body.String(), err)
	}
}

// newCatalogRouteServer binds real request parsing to a test-local catalog.
func newCatalogRouteServer(t *testing.T) (*ghttp.Server, *suggestionRoutes) {
	t.Helper()
	return catalogServer(t, struct{ wxauth.Service }{})
}

// catalogServer binds the protected catalog group with a test identity owner.
func catalogServer(t *testing.T, login wxauth.Service) (*ghttp.Server, *suggestionRoutes) {
	t.Helper()
	svc := &suggestionRoutes{}
	controller, err := NewV1(svc, routeCodes{}, login)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("factory-suggestions-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(g *ghttp.RouterGroup) {
		g.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetError() != nil {
				r.Response.WriteStatus(400)
				return
			}
			if r.GetHandlerResponse() != nil {
				r.Response.WriteJsonExit(r.GetHandlerResponse())
			}
		})
		g.Bind(controller)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	return server, svc
}

// TestShopCommissionBinding distinguishes omission on creation, explicit zero and invalid input.
func TestShopCommissionBinding(t *testing.T) {
	server, svc := newCatalogRouteServer(t)
	for _, method := range []string{"POST", "PUT"} {
		path := "/x/l3dp/api/v1/platform/shops"
		if method == "PUT" {
			path += "/1"
		}
		save := func(fields string, want int) {
			t.Helper()
			body := `{"code":"store","name":"门店","status":"active"` + fields + "}"
			req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(t.Context())
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			svc.shops = nil
			server.ServeHTTP(response, req)
			if want < 0 {
				if response.Code != 400 || len(svc.shops) != 0 {
					t.Errorf("%s invalid terms reached shop service: %s (%+v)", method, body, svc.shops)
				}
			} else if response.Code != 200 || len(svc.shops) != 1 || svc.shops[0].CommissionRateBps != want {
				t.Errorf("%s expected commission %d for %s, got %+v", method, want, body, svc.shops)
			}
		}
		if method == "POST" {
			save("", 1000)
			save(`,"commissionRateBps":0`, 0)
		} else {
			save(`,"version":0`, -1)
			save(`,"commissionRateBps":0`, -1)
		}
		save(`,"version":0,"commissionRateBps":0`, 0)
		save(`,"version":0,"commissionRateBps":10000`, 10000)
		for _, bad := range []string{"null", "true", "123.9", "-0.5", `"broken"`, `"0"`, "9223372036854775808"} {
			save(`,"version":0,"commissionRateBps":`+bad, -1)
			save(`,"version":`+bad+`,"commissionRateBps":0`, -1)
		}
	}
}

// accountRoutes records explicit JSON choices without mutating any account.
type accountRoutes struct {
	wxauth.Service
	calls []bool
}

func (s *accountRoutes) ReleaseAccount(_ context.Context, id int64, version string, phone bool) error {
	if id == 7 && version == strings.Repeat("a", 64) {
		s.calls = append(s.calls, phone)
	}
	return nil
}

// TestReleaseChoice only accepts a real boolean and checks the super-admin gate on every route.
func TestReleaseChoice(t *testing.T) {
	for _, dto := range []any{v1.CustomerAccountReq{}, v1.CustomerOpenIDReq{}, v1.CustomerReleaseReq{}} {
		if reflect.TypeOf(dto).Field(0).Tag.Get("permission") != "*:*:*" {
			t.Fatalf("missing privileged gate on %T", dto)
		}
	}
	login := &accountRoutes{}
	server, _ := catalogServer(t, login)
	for _, value := range []string{"false", "true", "null", `"false"`, `"yes"`, "0", "1", ""} {
		login.calls = nil
		body := `{"version":"` + strings.Repeat("a", 64) + `"`
		if value != "" {
			body += `,"releaseMobile":` + value
		}
		req := httptest.NewRequest("POST", "/x/l3dp/api/v1/platform/customers/7/account/release", strings.NewReader(body+"}")).WithContext(t.Context())
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		if value == "false" || value == "true" {
			if response.Code != 200 || len(login.calls) != 1 || login.calls[0] != (value == "true") {
				t.Errorf("choice %s lost: %d %v", value, response.Code, login.calls)
			}
		} else if response.Code != 400 || len(login.calls) != 0 {
			t.Errorf("accepted invalid choice %q", value)
		}
	}
}
