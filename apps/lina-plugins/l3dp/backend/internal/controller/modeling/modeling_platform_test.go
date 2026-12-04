// This file checks generated platform model route binding, bounded inputs and version forwarding.

package modeling

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// platformRouteModels records exact authorized-service delegation, leaving real scope/state tests to the service package.
type platformRouteModels struct {
	service.Service
	customerID int64
	page       int
	pageSize   int
	modelID    int64
	version    int
	lists      int
	reparses   int
}

func (m *platformRouteModels) ListForCustomer(_ context.Context, id int64, page, size int) (service.PlatformPage, error) {
	m.customerID, m.page, m.pageSize = id, page, size
	m.lists++
	return service.PlatformPage{Items: []service.PlatformModel{{Model: service.Model{ID: 31}, Version: 7}}, Total: 1}, nil
}

func (m *platformRouteModels) Reparse(_ context.Context, id int64, version int) error {
	m.modelID, m.version = id, version
	m.reparses++
	return nil
}

// TestPlatformModelRouteBinding verifies proper GET/POST resources and rejects invalid paging/version values before service calls.
func TestPlatformModelRouteBinding(t *testing.T) {
	owner := &platformRouteModels{}
	controller, err := NewV1(owner)
	if err != nil {
		t.Fatal(err)
	}
	server := ghttp.GetServer("platform-models-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.Group("/x", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if err := r.GetError(); err != nil {
				r.Response.WriteJsonExit(map[string]string{"error": err.Error()})
			}
			if out := r.GetHandlerResponse(); out != nil {
				r.Response.WriteJsonExit(out)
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
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest("GET", "/x/platform/customers/42/models?page=2&pageSize=5", nil).WithContext(t.Context()))
	var page service.PlatformPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if owner.customerID != 42 || owner.page != 2 || owner.pageSize != 5 || owner.lists != 1 || page.Items[0].Version != 7 {
		t.Fatalf("platform page route lost parameters/projection: %+v %s", owner, response.Body.String())
	}
	request := httptest.NewRequest("POST", "/x/platform/models/31/reparse", strings.NewReader(`{"version":7}`)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(httptest.NewRecorder(), request)
	if owner.modelID != 31 || owner.version != 7 || owner.reparses != 1 {
		t.Fatalf("manual reparse route lost its version: %+v", owner)
	}
	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x/platform/customers/42/models?pageSize=101", nil).WithContext(t.Context()))
	request = httptest.NewRequest("POST", "/x/platform/models/31/reparse", strings.NewReader(`{"version":-1}`)).WithContext(t.Context())
	request.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(httptest.NewRecorder(), request)
	if owner.lists != 1 || owner.reparses != 1 {
		t.Fatal("invalid paging/version reached model services")
	}
	if reflect.TypeOf(v1.PlatformListReq{}).Field(0).Tag.Get("permission") != "l3dp:customers:read" || reflect.TypeOf(v1.ReparseReq{}).Field(0).Tag.Get("permission") != "l3dp:orders:review" {
		t.Fatal("platform endpoints lost their host permission metadata")
	}
}
