// This file verifies host-authorized platform/shop identity exclusion against real rollback-only business mappings.
// Authorization grants stay outside CurrentContext, as on the actual host; no sys_user/role tables are created or changed.

package access

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// testBusinessContext reads only the official request-local identity projection.
type testBusinessContext struct{}

func (testBusinessContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentFromContext(ctx)
}

// testAuthorization keeps the real host's current-actor boolean contract outside the context projection.
type testAuthorization struct {
	authz.Service
	grants     map[authz.PermissionKey]bool
	batchCalls int
	error      error
	incomplete bool
}

func (s *testAuthorization) HasPermission(_ context.Context, key authz.PermissionKey) (bool, error) {
	return s.grants[key], s.error
}

func (s *testAuthorization) BatchHasPermissions(_ context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
	s.batchCalls++
	if s.error != nil {
		return nil, s.error
	}
	out := make(map[authz.PermissionKey]bool, len(keys))
	for _, key := range keys {
		out[key] = s.grants[key]
	}
	if s.incomplete {
		delete(out, keys[0])
	}
	return out, nil
}

// configureAccessTestDB preserves global configuration and never redirects a caller's ordinary development database.
func configureAccessTestDB(t *testing.T) {
	t.Helper()
	var (
		link     = os.Getenv("L3DP_TEST_DATABASE")
		original = slices.Clone(gdb.GetConfig("default"))
	)
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
}

// withAccessRollback runs Fatal-prone subtests inside an outer rollback transaction so no fixture can commit on Goexit.
func withAccessRollback(t *testing.T, run func(*testing.T, context.Context)) {
	t.Helper()
	configureAccessTestDB(t)
	rollback := gerror.New("rollback access identity fixture")
	err := dao.Shop.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("rollback-only", func(t *testing.T) { run(t, ctx) })
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("access transaction did not roll back: %v", err)
	}
}

// TestOperatorAuthorization checks original read-only grants, supported ranges, tenant isolation and no unearned platform permission.
// TestAccountManagerIdentity keeps manager-only platform grants out of both customer and merchant business identities.
func TestAccountManagerIdentity(t *testing.T) {
	withAccessRollback(t, func(t *testing.T, parent context.Context) {
		for _, permission := range []authz.PermissionKey{"l3dp:account-manager:read", "l3dp:account-manager:write", "l3dp:wechat-alerts:manage"} {
			svc, err := New(testBusinessContext{}, &testAuthorization{grants: map[authz.PermissionKey]bool{permission: true}})
			if err != nil {
				t.Fatal(err)
			}
			ctx := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9428301, Username: "13800000000", DataScope: 1})
			if _, err = svc.Operator(ctx, string(permission)); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.Customer(ctx); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("manager-only account treated as customer: %s %v", permission, err)
			}
			if _, err = svc.Shop(ctx); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("manager-only account treated as merchant: %s %v", permission, err)
			}
		}
	})
}

func TestOperatorAuthorization(t *testing.T) {
	withAccessRollback(t, func(t *testing.T, parent context.Context) {
		svc, err := New(testBusinessContext{}, &testAuthorization{grants: map[authz.PermissionKey]bool{"l3dp:shops:read": true}})
		if err != nil {
			t.Fatal(err)
		}
		for _, scope := range []int{1, 2} {
			ctx := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410201, DataScope: scope})
			if id, err := svc.Operator(ctx, "l3dp:shops:read"); err != nil || id != "9410201" {
				t.Fatalf("scope %d host grant rejected: %q %v", scope, id, err)
			}
			if _, err := svc.Operator(ctx, "l3dp:shops:write"); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("scope %d read-only host grant allowed write: %v", scope, err)
			}
		}
		for _, current := range []bizctxcap.CurrentContext{
			{UserID: 9410201}, {UserID: 9410201, DataScope: 3}, {UserID: 9410201, DataScope: 4},
			{UserID: 9410201, DataScope: 5}, {UserID: 9410201, DataScope: 6},
			{UserID: 9410201, DataScope: 1, DataScopeUnsupported: true},
			{UserID: 9410201, DataScope: 1, TenantID: 1}, {DataScope: 1},
		} {
			if _, err := svc.Operator(bizctxcap.WithCurrentContext(parent, current), "l3dp:shops:read"); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("out-of-range context accepted: %+v %v", current, err)
			}
		}
	})
}

// TestBusinessIdentityExclusion covers normal actors, all platform grants, conflicting mappings and revocation without constraining unrelated host roles.
func TestBusinessIdentityExclusion(t *testing.T) {
	withAccessRollback(t, func(t *testing.T, parent context.Context) {
		var (
			grants = &testAuthorization{grants: map[authz.PermissionKey]bool{"l3dp:shop:view": true, "system:user:query": true}}
			ctx    = bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410202, DataScope: 2})
		)
		svc, err := New(testBusinessContext{}, grants)
		if err != nil {
			t.Fatal(err)
		}
		shop, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: "a-" + rand.Text(), Name: "isolated identity fixture", Status: domain.Active}).InsertAndGetId()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = dao.ShopUser.Ctx(ctx).Data(do.ShopUser{ShopId: shop, HostUserId: "9410202", Status: domain.Active}).Insert(); err != nil {
			t.Fatal(err)
		}
		if identity, err := svc.HasShopIdentity(ctx); err != nil || !identity || grants.batchCalls != 0 {
			t.Fatalf("identity check recursively queried host permissions: identity=%t batches=%d err=%v", identity, grants.batchCalls, err)
		}
		identityBeforeScope := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410202})
		if identity, err := svc.HasShopIdentity(identityBeforeScope); err != nil || !identity || grants.batchCalls != 0 {
			t.Fatalf("active identity depended on role assembly or data scope: %t %v", identity, err)
		}
		if id, err := svc.Shop(ctx); err != nil || id != shop || grants.batchCalls != 1 {
			t.Fatalf("independent merchant or unrelated host role rejected: id=%d want=%d batch=%d err=%v", id, shop, grants.batchCalls, err)
		}
		for _, permission := range platformPermissions {
			grants.grants[permission] = true
			before := grants.batchCalls
			if _, err := svc.Shop(ctx); !bizerr.Is(err, domain.CodeDenied) || grants.batchCalls != before+1 {
				t.Fatalf("mixed platform permission %s reached shop or was not batched: %v", permission, err)
			}
			if _, err := svc.Operator(ctx, string(permission)); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("active merchant reached platform permission %s: %v", permission, err)
			}
			delete(grants.grants, permission)
		}
		// The host superadmin's effective platform grant is authoritative even if its old shop mapping was created before this rule.
		for _, key := range platformPermissions {
			grants.grants[key] = true
		}
		superadmin := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410202, DataScope: 1, IsSuperAdmin: true})
		if _, err := svc.Shop(superadmin); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("host superadmin reached old shop identity: %v", err)
		}
		if _, err := svc.Operator(superadmin, "l3dp:orders:read"); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("host superadmin bypassed the active shop identity: %v", err)
		}
		for _, key := range platformPermissions {
			delete(grants.grants, key)
		}
		grants.grants["l3dp:orders:read"] = true
		if _, err := svc.Shop(ctx); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("platform account with an old mapping reached shop: %v", err)
		}
		if _, err = dao.ShopUser.Ctx(ctx).Where(do.ShopUser{HostUserId: "9410202"}).Data(do.ShopUser{Status: domain.Disabled}).Update(); err != nil {
			t.Fatal(err)
		}
		if identity, err := svc.HasShopIdentity(ctx); err != nil || identity {
			t.Fatalf("disabled business mapping still active: %t %v", identity, err)
		}
		if id, err := svc.Operator(ctx, "l3dp:orders:read"); err != nil || id != "9410202" {
			t.Fatalf("disabled mapping prevented platform cleanup: %q %v", id, err)
		}
		delete(grants.grants, "l3dp:orders:read")
		if _, err := svc.Shop(ctx); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatalf("disabled mapping reached shop: %v", err)
		}
		for _, current := range []bizctxcap.CurrentContext{{UserID: 9410202, TenantID: 2}, {}} {
			other := bizctxcap.WithCurrentContext(parent, current)
			if _, err := svc.HasShopIdentity(other); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("cross-tenant/anonymous identity accepted: %+v %v", current, err)
			}
			if _, err := svc.Shop(other); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("cross-tenant/anonymous shop accepted: %+v %v", current, err)
			}
		}
		// Identity lookup is safe before any role data-scope projection exists, as required by host menu assembly.
		noScope := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410203, Username: "13800000000"})
		if identity, err := svc.HasShopIdentity(noScope); err != nil || identity {
			t.Fatalf("identity required an unrelated platform scope: %t %v", identity, err)
		}
		delete(grants.grants, "l3dp:shop:view")
		customer, err := svc.Customer(noScope)
		if err != nil || customer <= 0 {
			t.Fatalf("customer identity affected by platform/merchant exclusion: %d %v", customer, err)
		}
		now := time.Now().UTC()
		if _, err = dao.Customer.Ctx(noScope).Where(do.Customer{Id: customer}).Data(do.Customer{RegisteredAt: &now}).Update(); err != nil {
			t.Fatal(err)
		}
		grants.grants["l3dp:dashboard:read"] = true
		if _, err := svc.RegisteredCustomer(noScope); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("platform grants retained customer access: %v", err)
		}
		delete(grants.grants, "l3dp:dashboard:read")
		if got, err := svc.RegisteredCustomer(noScope); err != nil || got != customer {
			t.Fatalf("revoking platform grant lost explicit registration: %d %v", got, err)
		}
	})
}

// TestShopAuthorizationFailureNeverWidensScope refuses incomplete or unavailable owner snapshots before touching shop identity.
func TestShopAuthorizationFailureNeverWidensScope(t *testing.T) {
	var (
		failure = domain.Unavailable(errors.New("test owner unavailable"))
		owner   = &testAuthorization{grants: map[authz.PermissionKey]bool{"l3dp:shop:view": true}, error: failure}
		ctx     = bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410204})
	)
	svc, err := New(testBusinessContext{}, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Shop(ctx); !errors.Is(err, failure) {
		t.Fatalf("owner error became a valid shop: %v", err)
	}
	owner.error, owner.incomplete = nil, true
	if _, err := svc.Shop(ctx); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatalf("missing permission results opened shop: %v", err)
	}
}

// TestHasShopIdentityDatabaseFailure rejects failed business storage without querying authorization or inventing a mapping.
func TestHasShopIdentityDatabaseFailure(t *testing.T) {
	configureAccessTestDB(t)
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: "pgsql:postgres:postgres@tcp(127.0.0.1:1)/l3dp_test?sslmode=disable", MaxOpenConnCount: 1}}); err != nil {
		t.Fatal(err)
	}
	owner := &testAuthorization{}
	svc, err := New(testBusinessContext{}, owner)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410205}), time.Second)
	defer cancel()
	if found, err := svc.HasShopIdentity(ctx); found || !bizerr.Is(err, domain.CodeStorage) || owner.batchCalls != 0 {
		t.Fatalf("unavailable database opened identity: found=%t batches=%d err=%v", found, owner.batchCalls, err)
	}
}
