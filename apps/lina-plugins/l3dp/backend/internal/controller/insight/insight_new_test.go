// This file verifies generated insight route metadata binds while keeping platform and merchant projections distinct.

package insight

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	service "lina-plugin-l3dp/backend/internal/service/insight"
)

type routeService struct{ service.Service }

func (routeService) Platform(context.Context) (service.PlatformDashboard, error) {
	return service.PlatformDashboard{Snapshot: service.Snapshot{GeneratedAt: 1796006400000, TimeZone: "Asia/Shanghai", Daily: []service.Day{}}}, nil
}
func (routeService) Shop(context.Context) (service.ShopDashboard, error) {
	return service.ShopDashboard{ShopID: 17, Snapshot: service.Snapshot{GeneratedAt: 1796006400000, TimeZone: "Asia/Shanghai"}}, nil
}

// TestRouteBinding rejects missing injection and ensures a caller cannot change shop scope through query parameters.
func TestRouteBinding(t *testing.T) {
	if _, err := NewV1(nil); err == nil {
		t.Fatal("missing insight service accepted")
	}
	controller, err := NewV1(routeService{})
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("insight-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x/l3dp/api/v1", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if r.GetHandlerResponse() != nil {
				r.Response.WriteJsonExit(r.GetHandlerResponse())
			}
		})
		group.Bind(controller)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	for _, path := range []string{"/platform/insights", "/shop/insights?shopId=999"} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest("GET", "/x/l3dp/api/v1"+path, nil).WithContext(t.Context()))
		var body map[string]json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err, response.Body.String())
		}
		if response.Code != 200 || string(body["generatedAt"]) != "1796006400000" {
			t.Fatal("insight route failed", response.Code, response.Body.String())
		}
		if path[1:5] == "shop" && string(body["shopId"]) != "17" {
			t.Fatal("caller changed shop scope", response.Body.String())
		}
	}
}
