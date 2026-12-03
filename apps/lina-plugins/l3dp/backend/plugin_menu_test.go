// This file exercises the registered navigation callback with real GoFrame request contexts.
// It verifies one lookup per request, ordered filtering, caller isolation and management pass-through.

package backend

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/menutype"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// menuIdentityService implements only the identity read; accidental authorization calls fail the test.
type menuIdentityService struct {
	access.Service
	calls atomic.Int64
}

// HasShopIdentity derives the fixture identity from the current HTTP request without host authorization.
func (s *menuIdentityService) HasShopIdentity(ctx context.Context) (bool, error) {
	s.calls.Add(1)
	switch ghttp.RequestFromCtx(ctx).Header.Get("X-Test-Actor") {
	case "merchant":
		return true, nil
	case "failure":
		return false, gerror.New("identity storage unavailable")
	default:
		return false, nil
	}
}

// menuPluginService exposes only the published plugin state capability for navigation tests.
type menuPluginService struct {
	plugincap.Service
	state *menuPluginState
}

// State reuses the same injected fixture, mirroring the shared host capability.
func (s *menuPluginService) State() plugincap.StateService {
	if s.state == nil {
		return nil
	}
	return s.state
}

// menuPluginState records bounded state reads; other capability methods must never be called.
type menuPluginState struct {
	plugincap.StateService
	calls   atomic.Int64
	enabled bool
	failed  bool
}

// IsProviderEnabled returns the fixture owner state without querying a plugin-private model.
func (s *menuPluginState) IsProviderEnabled(_ context.Context, id plugincap.PluginID) (bool, error) {
	s.calls.Add(1)
	if id != plugincap.PluginID("linapro-content-notice") {
		return false, gerror.New("unexpected plugin state lookup")
	}
	if s.failed {
		return false, gerror.New("plugin state unavailable")
	}
	return s.enabled, nil
}

// TestMenuFilterRegistration verifies the real plugin publishes the existing host extension point.
func TestMenuFilterRegistration(t *testing.T) {
	p, ok := pluginhost.GetSourcePlugin(pluginID)
	if !ok {
		t.Fatal("l3dp source registration is missing")
	}
	filters := p.GetMenuFilters()
	if len(filters) != 1 || filters[0].Point != pluginhost.ExtensionPointMenuFilter || filters[0].Mode != pluginhost.CallbackExecutionModeBlocking || filters[0].Handler == nil {
		t.Fatalf("unexpected source menu registrations: %+v", filters)
	}
	keep, err := filters[0].Handler(t.Context(), navigationTestMenus()[0])
	if err != nil || !keep {
		t.Fatalf("non-navigation context changed: keep=%v err=%v", keep, err)
	}
}

// TestNavigationMenuFilter verifies ordering, exact shop matching and request-local identity reads.
func TestNavigationMenuFilter(t *testing.T) {
	var (
		service = &menuIdentityService{}
		filter  = &navigationMenuFilter{}
	)
	if err := filter.bind(nil, &menuPluginService{state: &menuPluginState{}}); err == nil {
		t.Fatal("missing startup access service accepted")
	}
	if err := filter.bind(service, &menuPluginService{state: &menuPluginState{enabled: true}}); err != nil {
		t.Fatal(err)
	}
	server := navigationTestServer(t, filter.keep)
	for _, tc := range []struct {
		name, actor string
		want        []string
	}{
		{"administrator", "admin", []string{"host:system", "plugin:l3dp:orders-read", "plugin:other:page", "plugin:l3dp:materials-read"}},
		{"merchant", "merchant", navigationMerchantKeys()},
		{"ordinary account", "ordinary", []string{"host:system", "plugin:l3dp:orders-read", "plugin:other:page", "plugin:l3dp:materials-read"}},
		{"failed identity", "failure", []string{}},
		{"administrator after merchant", "admin", []string{"host:system", "plugin:l3dp:orders-read", "plugin:other:page", "plugin:l3dp:materials-read"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := service.calls.Load()
			got := navigationTestRequest(t, server, http.MethodGet, navigationMenuPath, tc.actor)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("navigation=%v, want %v", got, tc.want)
			}
			if calls := service.calls.Load() - before; calls != 1 {
				t.Fatalf("identity looked up %d times for a full menu list", calls)
			}
		})
	}
}

// TestNavigationMenuManagementPassThrough prevents actor filtering from changing role grants or token permissions.
func TestNavigationMenuManagementPassThrough(t *testing.T) {
	var (
		service = &menuIdentityService{}
		filter  = &navigationMenuFilter{}
	)
	if err := filter.bind(service, &menuPluginService{state: &menuPluginState{enabled: true}}); err != nil {
		t.Fatal(err)
	}
	server := navigationTestServer(t, filter.keep)
	want := navigationMenuKeys()
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/menu"},
		{http.MethodGet, "/api/v1/menu/role/17"},
		{http.MethodPut, "/api/v1/role/17"},
		{http.MethodPost, navigationMenuPath},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			got := navigationTestRequest(t, server, tc.method, tc.path, "merchant")
			if !slices.Equal(got, want) {
				t.Fatalf("management menus changed: %v", got)
			}
		})
	}
	if calls := service.calls.Load(); calls != 0 {
		t.Fatalf("management/permission reads performed %d identity lookups", calls)
	}
}

// TestNavigationMenuUnboundFailsClosed prevents an incomplete startup from exposing another business identity.
func TestNavigationMenuUnboundFailsClosed(t *testing.T) {
	filter := &navigationMenuFilter{}
	server := navigationTestServer(t, filter.keep)
	if got := navigationTestRequest(t, server, http.MethodGet, navigationMenuPath, "merchant"); len(got) != 0 {
		t.Fatalf("unbound navigation exposed menus: %v", got)
	}
}

// navigationTestMenus retains a deliberately mixed order from the host's already sorted menu query.
func navigationTestMenus() []pluginhost.MenuDescriptor {
	var menus []pluginhost.MenuDescriptor
	for i, key := range navigationMenuKeys() {
		menus = append(menus, pluginhost.NewMenuDescriptor(i+1, 0, key, "/"+key, "", "", key, menutype.Menu.String(), 1, 1))
	}
	return menus
}

// navigationTestServer uses the published callback signature with GoFrame-owned request memo storage.
func navigationTestServer(t *testing.T, keep pluginhost.MenuFilterHandler) *ghttp.Server {
	t.Helper()
	server := ghttp.GetServer("l3dp-navigation-" + rand.Text())
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	handler := func(r *ghttp.Request) {
		keys := make([]string, 0)
		for _, menu := range navigationTestMenus() {
			visible, err := keep(r.Context(), menu)
			if err != nil {
				r.Response.WriteStatus(http.StatusInternalServerError)
				return
			}
			if visible {
				keys = append(keys, menu.MenuKey())
			}
		}
		r.Response.WriteJson(keys)
	}
	for _, path := range []string{navigationMenuPath, "/api/v1/menu", "/api/v1/menu/role/17", "/api/v1/role/17"} {
		server.BindHandler(path, handler)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	return server
}

// navigationTestRequest performs one isolated HTTP request and reads its filtered menu keys.
func navigationTestRequest(t *testing.T, server *ghttp.Server, method, path, actor string) []string {
	t.Helper()
	var (
		recorder = httptest.NewRecorder()
		request  = httptest.NewRequest(method, path, nil).WithContext(t.Context())
		keys     []string
	)
	request.Header.Set("X-Test-Actor", actor)
	server.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("route returned %d: %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

// TestNavigationMenuPermissionPurposeSamePath keeps raw grants intact on a navigation cold-cache rebuild.
func TestNavigationMenuPermissionPurposeSamePath(t *testing.T) {
	var (
		service = &menuIdentityService{}
		filter  = &navigationMenuFilter{}
	)
	if err := filter.bind(service, &menuPluginService{state: &menuPluginState{enabled: true}}); err != nil {
		t.Fatal(err)
	}
	server := navigationTestServer(t, func(ctx context.Context, menu pluginhost.MenuDescriptor) (bool, error) {
		return filter.keep(pluginhost.WithMenuFilterPurpose(ctx, pluginhost.MenuFilterPurposePermission), menu)
	})
	got := navigationTestRequest(t, server, http.MethodGet, navigationMenuPath, "merchant")
	if len(got) != len(navigationTestMenus()) {
		t.Fatalf("permission assembly changed menu grants: %v", got)
	}
	if calls := service.calls.Load(); calls != 0 {
		t.Fatalf("permission assembly queried identity %d times", calls)
	}
}

// navigationMerchantKeys lists the four root pages in their default landing order.
func navigationMerchantKeys() []string {
	return []string{shopMenuKey, shopOrderMenuKey, shopSettlementMenuKey, shopNoticeMenuKey}
}

// TestShopMenuAllowlist rejects the retired directories and standalone QR page.
func TestShopMenuAllowlist(t *testing.T) {
	for _, key := range []string{"plugin:l3dp:shop", "plugin:l3dp:shop-orders", "plugin:l3dp:shop-settlements", "plugin:l3dp:shop-notices"} {
		if !isShopMenu(key) {
			t.Errorf("merchant page %q is missing", key)
		}
	}
	for _, key := range []string{"plugin:l3dp:shop-business", "plugin:l3dp:my-shop", "plugin:l3dp:shop-qrcode", "plugin:l3dp:shop-other"} {
		if isShopMenu(key) {
			t.Errorf("undeclared merchant key %q was accepted", key)
		}
	}
}

// navigationMenuKeys mixes merchant and host entries while preserving deterministic source order.
func navigationMenuKeys() []string {
	keys := []string{"host:system", "plugin:l3dp:orders-read"}
	keys = append(keys, navigationMerchantKeys()...)
	return append(keys, "plugin:other:page", "plugin:l3dp:materials-read")
}

// TestNavigationNoticeState verifies owner disable/error hiding, recovery and one snapshot read per request.
func TestNavigationNoticeState(t *testing.T) {
	var (
		accessService = &menuIdentityService{}
		state         = &menuPluginState{enabled: true}
		filter        = &navigationMenuFilter{}
	)
	if err := filter.bind(accessService, nil); err == nil {
		t.Fatal("missing plugin capability accepted")
	}
	if err := filter.bind(accessService, &menuPluginService{}); err == nil {
		t.Fatal("missing plugin state accepted")
	}
	if err := filter.bind(accessService, &menuPluginService{state: state}); err != nil {
		t.Fatal(err)
	}
	server := navigationTestServer(t, filter.keep)
	for _, tc := range []struct {
		name            string
		enabled, failed bool
	}{
		{"enabled", true, false}, {"disabled", false, false}, {"lookup failed", true, true}, {"restored", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state.enabled, state.failed = tc.enabled, tc.failed
			before := state.calls.Load()
			got := navigationTestRequest(t, server, http.MethodGet, navigationMenuPath, "merchant")
			want := navigationMerchantKeys()
			if !tc.enabled || tc.failed {
				want = slices.DeleteFunc(want, func(key string) bool { return key == shopNoticeMenuKey })
			}
			if !slices.Equal(got, want) {
				t.Fatalf("navigation=%v, want %v", got, want)
			}
			if calls := state.calls.Load() - before; calls != 1 {
				t.Fatalf("plugin state read %d times for a full menu list", calls)
			}
		})
	}
	before := state.calls.Load()
	navigationTestRequest(t, server, http.MethodGet, navigationMenuPath, "admin")
	navigationTestRequest(t, server, http.MethodGet, "/api/v1/menu", "merchant")
	if state.calls.Load() != before {
		t.Fatal("non-merchant navigation or grants queried notice state")
	}
	if isShopMenu("plugin:l3dp:shop-other") {
		t.Fatal("unknown merchant-looking key accepted")
	}
}
