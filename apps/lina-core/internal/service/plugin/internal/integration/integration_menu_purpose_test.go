// This file reproduces permission rebuilding inside the navigation HTTP request.
// The source callback must distinguish the host operation without inspecting URL or stack.

package integration

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/internal/model/entity"
	"lina-core/internal/service/plugin/internal/catalog"
	"lina-core/pkg/plugin/pluginhost"
)

// purposeCatalog provides a fixed manifest page without a database fixture.
type purposeCatalog struct {
	catalog.Service
	manifest *catalog.Manifest
}

// ScanManifests returns the one enabled source callback owner used by this test.
func (c purposeCatalog) ScanManifests() ([]*catalog.Manifest, error) {
	return []*catalog.Manifest{c.manifest}, nil
}

// purposeResponse records permissions rebuilt first and navigation filtered second in the same request.
type purposeResponse struct {
	Permissions     []string `json:"permissions"`
	Navigation      []string `json:"navigation"`
	AfterNavigation []string `json:"afterNavigation"`
}

// TestMenuFilterPurposeSameNavigationRequest reproduces the cold-cache call order with real HTTP context.
func TestMenuFilterPurposeSameNavigationRequest(t *testing.T) {
	var (
		pluginID    = "purpose-test-" + rand.Text()
		shopKey     = "plugin:" + pluginID + ":shop"
		platformKey = "plugin:" + pluginID + ":platform"
		source      = pluginhost.NewDeclarations(pluginID)
		legacyCalls int
	)
	if err := source.Access().RegisterMenuFilter(pluginhost.ExtensionPointMenuFilter, pluginhost.CallbackExecutionModeBlocking,
		func(ctx context.Context, menu pluginhost.MenuDescriptor) (bool, error) {
			if ghttp.RequestFromCtx(ctx).URL.Path != "/api/v1/menus/all" {
				t.Error("callback lost original request")
			}
			if pluginhost.MenuFilterPurposeFromContext(ctx) == pluginhost.MenuFilterPurposePermission {
				return true, nil
			}
			return menu.MenuKey() == shopKey, nil
		}); err != nil {
		t.Fatal(err)
	}
	// An existing callback that does not read purpose must still run for both operations.
	if err := source.Access().RegisterMenuFilter(pluginhost.ExtensionPointMenuFilter, pluginhost.CallbackExecutionModeBlocking,
		func(context.Context, pluginhost.MenuDescriptor) (bool, error) { legacyCalls++; return true, nil }); err != nil {
		t.Fatal(err)
	}
	cleanup, err := pluginhost.RegisterSourcePluginForTest(source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	svc := &serviceImpl{catalogSvc: purposeCatalog{manifest: &catalog.Manifest{ID: pluginID}}, sharedState: newSharedState()}
	svc.storeLoadedEnabledSnapshot(t.Context(), map[string]bool{pluginID: true})
	menus := []*entity.SysMenu{
		{Id: 1, MenuKey: platformKey, Perms: "purpose:platform:read"},
		{Id: 2, MenuKey: shopKey, Perms: "purpose:shop:view"},
	}
	server := ghttp.GetServer("purpose-http-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	server.BindHandler("/api/v1/menus/all", func(r *ghttp.Request) {
		var response purposeResponse
		// This is the real integration entry used while rebuilding the role-owned token snapshot.
		for _, menu := range svc.FilterPermissionMenus(r.Context(), menus) {
			response.Permissions = append(response.Permissions, menu.Perms)
		}
		for _, menu := range svc.FilterMenus(r.Context(), menus) {
			response.Navigation = append(response.Navigation, menu.MenuKey)
		}
		// Re-enter permission assembly after navigation to reject a sticky operation label.
		for _, menu := range svc.FilterPermissionMenus(r.Context(), menus) {
			response.AfterNavigation = append(response.AfterNavigation, menu.Perms)
		}
		if pluginhost.MenuFilterPurposeFromContext(r.Context()) != pluginhost.MenuFilterPurposeNavigation {
			t.Error("operation purpose mutated the request context")
		}
		r.Response.WriteJson(response)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest("GET", "/api/v1/menus/all", nil).WithContext(t.Context()))
	var response purposeResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Permissions) != 2 || response.Permissions[0] != "purpose:platform:read" || response.Permissions[1] != "purpose:shop:view" {
		t.Fatalf("navigation callback changed permissions: %+v", response)
	}
	if len(response.Navigation) != 1 || response.Navigation[0] != shopKey {
		t.Fatalf("navigation was not narrowed: %+v", response)
	}
	if len(response.AfterNavigation) != 2 || response.AfterNavigation[0] != response.Permissions[0] || response.AfterNavigation[1] != response.Permissions[1] {
		t.Fatalf("permission purpose was contaminated by navigation: %+v", response)
	}
	if legacyCalls != 5 {
		t.Fatalf("legacy menu filter calls=%d, want 5", legacyCalls)
	}
}
