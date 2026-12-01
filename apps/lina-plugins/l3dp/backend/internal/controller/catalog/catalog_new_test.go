// This file verifies typed factory suggestions bind with the declared factory-read metadata and bounded DTO.

package catalog

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
)

type suggestionRoutes struct{ service.Service }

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
	controller, err := NewV1(suggestionRoutes{}, routeCodes{})
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("factory-suggestions-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(g *ghttp.RouterGroup) {
		g.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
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
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/api/v1/platform/orders/17/factory-suggestions", nil).WithContext(t.Context()))
	var out service.FactorySuggestions
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil || response.Code != 200 || out.OrderID != 17 || out.Reason != service.SuggestionNoMatch {
		t.Fatalf("factory suggestions route failed: %d %s %v", response.Code, response.Body.String(), err)
	}
}
