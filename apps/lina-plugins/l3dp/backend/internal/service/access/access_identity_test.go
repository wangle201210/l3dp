// This file verifies write-free existing-customer reads, concurrent first visits and exclusion of administrative identities.

package access

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// TestExistingCustomerLookupIsReadOnly catches even INSERT ON CONFLICT DO NOTHING by using a database-enforced read-only transaction.
func TestExistingCustomerLookupIsReadOnly(t *testing.T) {
	configureAccessTestDB(t)
	var (
		ctx = bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410210, Username: "13800000000"})
		now = time.Now().UTC()
	)
	id, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "9410210", RegisteredAt: &now}).InsertAndGetId()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := dao.Customer.Ctx(context.WithoutCancel(ctx)).Where(do.Customer{Id: id, HostUserId: "9410210"}).Delete(); err != nil {
			t.Error(err)
		}
	})
	svc, err := New(testBusinessContext{}, &testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	options := gdb.DefaultTxOptions()
	options.ReadOnly = true
	err = dao.Customer.DB().TransactionWithOptions(ctx, options, func(ctx context.Context, _ gdb.TX) error {
		for range 3 {
			got, err := svc.Customer(ctx)
			if err != nil {
				return err
			}
			if got != id {
				t.Errorf("existing customer changed: got=%d want=%d", got, id)
			}
			if got, err := svc.RegisteredCustomer(ctx); err != nil || got != id {
				t.Errorf("registered customer read: got=%d want=%d err=%v", got, id, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal("customer lookup attempted a write in a read-only transaction", err)
	}
}

// customerLookupResult keeps concurrent lookup outcomes separate from mutable authorization test counters.
type customerLookupResult struct {
	id  int64
	err error
}

// TestConcurrentFirstCustomerVisits creates one profile through independent request actors and cleans only its own unbound fixture.
func TestConcurrentFirstCustomerVisits(t *testing.T) {
	configureAccessTestDB(t)
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410211, Username: "13800000000"})
	count, err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: "9410211"}).Count()
	if err != nil || count != 0 {
		t.Fatalf("fixture already exists: count=%d err=%v", count, err)
	}
	t.Cleanup(func() {
		if _, err := dao.Customer.Ctx(context.WithoutCancel(ctx)).Where(do.Customer{HostUserId: "9410211"}).Delete(); err != nil {
			t.Error(err)
		}
	})
	var (
		start   = make(chan struct{})
		results = make(chan customerLookupResult, 8)
	)
	for range cap(results) {
		go func() {
			svc, err := New(testBusinessContext{}, &testAuthorization{})
			if err != nil {
				results <- customerLookupResult{err: err}
				return
			}
			<-start
			id, err := svc.Customer(ctx)
			results <- customerLookupResult{id: id, err: err}
		}()
	}
	close(start)
	var id int64
	for range cap(results) {
		result := <-results
		if result.err != nil || result.id <= 0 {
			t.Errorf("first visit: id=%d err=%v", result.id, result.err)
			continue
		}
		if id == 0 {
			id = result.id
		}
		if result.id != id {
			t.Errorf("concurrent visit created a different profile: got=%d want=%d", result.id, id)
		}
	}
	if count, err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: "9410211"}).Count(); err != nil || count != 1 {
		t.Fatalf("first visits did not converge: count=%d err=%v", count, err)
	}
}

// TestCustomerRejectsAdministrativeIdentity prevents accidental customer creation and denies old registered profiles after management grants.
func TestCustomerRejectsAdministrativeIdentity(t *testing.T) {
	withAccessRollback(t, func(t *testing.T, parent context.Context) {
		var (
			grants = &testAuthorization{grants: make(map[authz.PermissionKey]bool)}
			ctx    = bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410212, Username: "13800000000"})
		)
		svc, err := New(testBusinessContext{}, grants)
		if err != nil {
			t.Fatal(err)
		}
		for _, permission := range customerExcludedPermissions {
			grants.grants[permission] = true
			if _, err := svc.Customer(ctx); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("management permission %s created customer: %v", permission, err)
			}
			delete(grants.grants, permission)
		}
		superadmin := bizctxcap.WithCurrentContext(parent, bizctxcap.CurrentContext{UserID: 9410212, Username: "13800000000", IsSuperAdmin: true})
		if _, err := svc.Customer(superadmin); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("superadmin created customer: %v", err)
		}
		shop, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: "cust-" + rand.Text(), Name: "identity fixture", Status: domain.Active}).InsertAndGetId()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dao.ShopUser.Ctx(ctx).Data(do.ShopUser{HostUserId: "9410212", ShopId: shop, Status: domain.Active}).Insert(); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Customer(ctx); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("active shop mapping without a role created customer: %v", err)
		}
		if count, err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: "9410212"}).Count(); err != nil || count != 0 {
			t.Fatalf("rejected actors left customer profiles: count=%d err=%v", count, err)
		}
		now := time.Now().UTC()
		if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "9410212", RegisteredAt: &now}).Insert(); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RegisteredCustomer(ctx); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("active merchant used an old registered customer profile: %v", err)
		}
		for _, current := range []bizctxcap.CurrentContext{{UserID: 9410212, Username: "13800000000", TenantID: 2}, {}} {
			if _, err := svc.Customer(bizctxcap.WithCurrentContext(parent, current)); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("anonymous/cross-tenant customer created: %+v %v", current, err)
			}
		}
	})
}

// TestCustomerAuthorizationFailureNeverCreates fails closed before profile reads or writes when the host permission snapshot is unavailable.
func TestCustomerAuthorizationFailureNeverCreates(t *testing.T) {
	var (
		failure = domain.Unavailable(errors.New("test permission owner unavailable"))
		owner   = &testAuthorization{error: failure}
		ctx     = bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410213, Username: "13800000000"})
	)
	svc, err := New(testBusinessContext{}, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Customer(ctx); !errors.Is(err, failure) {
		t.Fatalf("unavailable permissions allowed profile creation: %v", err)
	}
	owner.error, owner.incomplete = nil, true
	if _, err := svc.RegisteredCustomer(ctx); !bizerr.Is(err, domain.CodeUnavailable) {
		t.Fatalf("incomplete permissions allowed registered access: %v", err)
	}
}

// TestCustomerRequiresMobile rejects non-mobile sessions before profile access, including existing registrations.
func TestCustomerRequiresMobile(t *testing.T) {
	svc, err := New(testBusinessContext{}, &testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "oidc-123456789abcdef0", "12800000000", "1380000000", "138000000001"} {
		ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 9410211, Username: name})
		if _, err := svc.Customer(ctx); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("non-mobile name %q reached customer profile: %v", name, err)
		}
		if _, err := svc.RegisteredCustomer(ctx); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("non-mobile name %q reached registration: %v", name, err)
		}
	}
}
