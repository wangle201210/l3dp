// This file filters navigation through the published source-plugin menu callback.
// Identity is read once per HTTP request; management and role grants are untouched.

package backend

import (
	"context"
	"net/http"
	"sync"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Navigation constants identify only the host route projection and our own shop entry.
const (
	navigationMenuPath = "/api/v1/menus/all"
	shopMenuKey        = "plugin:l3dp:shop"
)

// navigationIdentityKey isolates this plugin's memo in the current GoFrame request.
type navigationIdentityKey struct{}

// navigationIdentity retains both successful and failed reads for this request only.
type navigationIdentity struct {
	shop   bool
	denied bool
}

// navigationMenuFilter holds only the shared startup-injected access service.
// Its mutex protects runtime registration; business identity is never stored here.
type navigationMenuFilter struct {
	mu     sync.RWMutex
	access access.Service
}

// bind publishes the already constructed shared access service during HTTP startup.
func (f *navigationMenuFilter) bind(service access.Service) error {
	if service == nil {
		return gerror.New("l3dp navigation requires the shared access service")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.access = service
	return nil
}

// keep narrows only the navigation projection, including the host super-admin path.
// Raw menu administration, role grants and permission snapshots must stay unchanged.
func (f *navigationMenuFilter) keep(ctx context.Context, menu pluginhost.MenuDescriptor) (bool, error) {
	if pluginhost.MenuFilterPurposeFromContext(ctx) == pluginhost.MenuFilterPurposePermission {
		return true, nil
	}
	r := ghttp.RequestFromCtx(ctx)
	if r == nil || r.Method != http.MethodGet || r.URL.Path != navigationMenuPath {
		return true, nil
	}
	identity, ok := r.GetCtxVar(navigationIdentityKey{}).Interface().(*navigationIdentity)
	if !ok {
		identity = f.identity(ctx)
		r.SetCtxVar(navigationIdentityKey{}, identity)
	}
	if identity.denied || menu == nil {
		return false, nil
	}
	if identity.shop {
		return menu.MenuKey() == shopMenuKey, nil
	}
	return menu.MenuKey() != shopMenuKey, nil
}

// identity delegates to the business-owned mapping read without permission checks.
// Callback errors are converted to an explicit deny because the host otherwise skips failed filters.
func (f *navigationMenuFilter) identity(ctx context.Context) *navigationIdentity {
	f.mu.RLock()
	service := f.access
	f.mu.RUnlock()
	if service == nil {
		logger.Warning(ctx, "l3dp navigation identity is unavailable")
		return &navigationIdentity{denied: true}
	}
	shop, err := service.HasShopIdentity(ctx)
	if err != nil {
		logger.Warningf(ctx, "l3dp navigation identity lookup failed: %v", err)
		return &navigationIdentity{denied: true}
	}
	return &navigationIdentity{shop: shop}
}
