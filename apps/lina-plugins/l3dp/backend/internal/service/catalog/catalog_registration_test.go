// This file verifies explicit registration, pure first-visit reads and permanent first-scan attribution under a roleless identity.

package catalog

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// TestExplicitCustomerRegistration does not treat a scan-created business profile or authenticated host account as confirmed registration.
func TestExplicitCustomerRegistration(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	admin := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410150, DataScope: 1, IsSuperAdmin: true})
	rollback := gerror.New("rollback explicit registration fixture")
	err = dao.Customer.Transaction(admin, func(ctx context.Context, _ gdb.TX) error {
		t.Run("confirm preserves scan and never grants management", func(t *testing.T) {
			customerCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410151})
			before, err := svc.Registration(customerCtx)
			if err != nil || before.CustomerID != 0 || before.RegisteredAt != 0 {
				t.Fatalf("first registration read: %+v %v", before, err)
			}
			count, err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: "410151"}).Count()
			if err != nil || count != 0 {
				t.Fatalf("GET created a customer profile: %d %v", count, err)
			}
			if _, err := actor.RegisteredCustomer(customerCtx); !bizerr.Is(err, domain.CodeRegistrationRequired) {
				t.Fatal("new host account bypassed registration", err)
			}
			shop := ShopInput{Code: "registration-first-shop", Name: "注册绑定门店", Status: string(domain.Active), CommissionRateBps: 1000}
			shopID, err := svc.SaveShop(ctx, 0, shop)
			if err != nil {
				t.Fatal(err)
			}
			bound, err := svc.BindShop(customerCtx, shop.Code)
			if err != nil || bound.ShopID != shopID {
				t.Fatalf("first scan: %+v %v", bound, err)
			}
			if _, err := actor.RegisteredCustomer(customerCtx); !bizerr.Is(err, domain.CodeRegistrationRequired) {
				t.Fatal("scan counted as explicit registration", err)
			}
			confirmed, err := svc.RegisterCustomer(customerCtx)
			if err != nil || confirmed.CustomerID != bound.ID || confirmed.ShopID != bound.ShopID || confirmed.BoundAt != bound.BoundAt || confirmed.RegisteredAt <= 0 {
				t.Fatalf("registration replaced attribution: %+v %v", confirmed, err)
			}
			again, err := svc.RegisterCustomer(customerCtx)
			if err != nil || again != confirmed {
				t.Fatalf("registration replay changed its confirmation: %+v %+v %v", confirmed, again, err)
			}
			rescanned, err := svc.BindShop(customerCtx, "unrelated-shop")
			if err != nil || rescanned != bound {
				t.Fatalf("registered customer lost original shop: %+v %v", rescanned, err)
			}
			if id, err := actor.RegisteredCustomer(customerCtx); err != nil || id != confirmed.CustomerID {
				t.Fatalf("roleless registered customer denied: %d %v", id, err)
			}
			if _, err := actor.Operator(customerCtx, "l3dp:shops:write"); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("registration granted management access", err)
			}
			otherCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410152})
			other, err := svc.Registration(otherCtx)
			if err != nil || other.CustomerID != 0 || other.RegisteredAt != 0 {
				t.Fatalf("another account inherited registration: %+v %v", other, err)
			}
			if _, err := actor.RegisteredCustomer(otherCtx); !bizerr.Is(err, domain.CodeRegistrationRequired) {
				t.Fatal("another account inherited upload qualification", err)
			}
		})
		t.Run("registration without a shop keeps direct attribution", func(t *testing.T) {
			customerCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410153})
			shop := ShopInput{Code: "after-registration", Name: "注册后扫码门店", Status: string(domain.Active), CommissionRateBps: 1000}
			if _, err := svc.SaveShop(ctx, 0, shop); err != nil {
				t.Fatal(err)
			}
			direct, err := svc.RegisterCustomer(customerCtx)
			if err != nil || direct.CustomerID <= 0 || direct.RegisteredAt <= 0 || direct.ShopID != 0 || direct.BoundAt != 0 {
				t.Fatalf("expected registered direct customer: %+v %v", direct, err)
			}
			for _, code := range []string{"unknown-shop", shop.Code, shop.Code} {
				result, err := svc.BindShop(customerCtx, code)
				if err != nil || result != (PublicCustomer{ID: direct.CustomerID}) {
					t.Errorf("scan %q changed direct attribution: %+v %v", code, result, err)
				}
			}
			current, err := svc.Registration(customerCtx)
			if err != nil || current != direct {
				t.Fatalf("stored registration changed: %+v %v", current, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("registration fixture did not roll back: %v", err)
	}
}
