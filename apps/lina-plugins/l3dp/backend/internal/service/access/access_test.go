// This file verifies host authorization is authoritative even when context permission fields are empty.

package access

import (
	"context"
	"testing"

	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
)

// testBusinessContext reads only the official request-local identity projection.
type testBusinessContext struct{}

func (testBusinessContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentFromContext(ctx)
}

// testAuthorization keeps grants outside CurrentContext, matching the real host boundary.
type testAuthorization struct{ authz.Service }

func (testAuthorization) HasPermission(_ context.Context, key authz.PermissionKey) (bool, error) {
	return key == "l3dp:shops:read", nil
}

// TestOperatorAuthorization checks read-only grants, every unsupported range and tenant isolation.
func TestOperatorAuthorization(t *testing.T) {
	svc, err := New(testBusinessContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []int{1, 2} {
		ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410201, DataScope: scope})
		if id, err := svc.Operator(ctx, "l3dp:shops:read"); err != nil || id != "410201" {
			t.Fatalf("scope %d host grant rejected: %q %v", scope, id, err)
		}
		if _, err := svc.Operator(ctx, "l3dp:shops:write"); err == nil {
			t.Fatalf("scope %d read-only host grant allowed write", scope)
		}
	}
	for _, current := range []bizctxcap.CurrentContext{
		{UserID: 410201},
		{UserID: 410201, DataScope: 3},
		{UserID: 410201, DataScope: 4},
		{UserID: 410201, DataScope: 5},
		{UserID: 410201, DataScope: 6},
		{UserID: 410201, DataScope: 1, DataScopeUnsupported: true},
		{UserID: 410201, DataScope: 1, TenantID: 1},
		{DataScope: 1},
	} {
		ctx := bizctxcap.WithCurrentContext(t.Context(), current)
		if _, err := svc.Operator(ctx, "l3dp:shops:read"); err == nil {
			t.Fatalf("out-of-range context accepted: %+v", current)
		}
	}
}
