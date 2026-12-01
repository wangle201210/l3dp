// This file verifies real catalog authorization, mapping revocation and customer-only attribution responses.

package catalog

import (
	"context"
	"encoding/json"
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

// TestCatalogPermissionBoundaries exercises grants and actor mappings without granting host roles implicitly.
func TestCatalogPermissionBoundaries(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback catalog permissions")
	admin := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410111, IsSuperAdmin: true, DataScope: 1})
	err = dao.Shop.Transaction(admin, func(ctx context.Context, _ gdb.TX) error {
		t.Run("read-only scopes revocation and private fields", func(t *testing.T) {
			shop := ShopInput{Code: "test-permission-shop", Name: "权限边界门店", Status: string(domain.Active), CommissionRateBps: 1000}
			shopID, err := svc.SaveShop(ctx, 0, shop)
			if err != nil {
				t.Fatal(err)
			}
			shop.Code = "test-permission-other"
			otherID, err := svc.SaveShop(ctx, 0, shop)
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.SetMember(ctx, shopID, MemberInput{HostUserID: "410112", Status: string(domain.Active)}); err != nil {
				t.Fatal(err)
			}
			if err := svc.SetMember(ctx, otherID, MemberInput{HostUserID: "410113", Status: string(domain.Active)}); err != nil {
				t.Fatal(err)
			}
			read := bizctxcap.CurrentContext{UserID: 410115, DataScope: 1, Permissions: []string{"l3dp:shops:read", "l3dp:factories:read", "l3dp:materials:read", "l3dp:customers:read"}}
			readCtx := bizctxcap.WithCurrentContext(ctx, read)
			q := Query{Page: 1, PageSize: 20}
			if _, err := svc.Shops(readCtx, q); err != nil {
				t.Fatal("authorized non-admin read rejected", err)
			}
			if _, err := svc.Factories(readCtx, q); err != nil {
				t.Fatal("factory read rejected", err)
			}
			if _, err := svc.Materials(readCtx, q, true); err != nil {
				t.Fatal("material read rejected", err)
			}
			if _, err := svc.Customers(readCtx, q); err != nil {
				t.Fatal("customer read rejected", err)
			}
			if _, err := svc.Members(readCtx, shopID, q); err != nil {
				t.Fatal("member read rejected", err)
			}
			if _, err := svc.SaveShop(readCtx, shopID, shop); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("read-only shop update allowed", err)
			}
			if err := svc.DeleteShop(readCtx, shopID); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("read-only shop delete allowed", err)
			}
			if err := svc.SetMember(readCtx, shopID, MemberInput{HostUserID: "410112", Status: string(domain.Disabled)}); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("read-only member authorization allowed", err)
			}
			if _, err := svc.SaveFactory(readCtx, 0, FactoryInput{}); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("read-only factory create allowed", err)
			}
			if _, err := svc.SaveMaterial(readCtx, 0, MaterialInput{}); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("read-only material create allowed", err)
			}
			// Possessing a shop mapping never grants any platform list permission.
			shopActor := bizctxcap.CurrentContext{UserID: 410113, DataScope: 2, Permissions: []string{"l3dp:shop:view"}}
			shopCtx := bizctxcap.WithCurrentContext(ctx, shopActor)
			if mine, err := svc.MyShop(shopCtx); err != nil || mine.ID != otherID {
				t.Fatalf("current actor mapping escaped its shop: %+v %v", mine, err)
			}
			if _, err := svc.Shops(shopCtx, q); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("mapping granted platform shop list", err)
			}
			if _, err := svc.Customers(shopCtx, q); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("mapping granted platform customer list", err)
			}
			shopActor.Permissions = nil
			if _, err := svc.MyShop(bizctxcap.WithCurrentContext(ctx, shopActor)); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("revoked host shop permission still accessed mapping", err)
			}
			for _, scope := range []int{3, 4, 5, 6} {
				restricted := read
				restricted.DataScope = scope
				restricted.Permissions = append(append([]string{}, read.Permissions...), "l3dp:shops:write")
				restrictedCtx := bizctxcap.WithCurrentContext(ctx, restricted)
				if _, err := svc.Shops(restrictedCtx, q); !bizerr.Is(err, domain.CodeDenied) {
					t.Fatalf("restricted scope %d read platform data: %v", scope, err)
				}
				if _, err := svc.SaveShop(restrictedCtx, shopID, shop); !bizerr.Is(err, domain.CodeDenied) {
					t.Fatalf("restricted scope %d modified platform data: %v", scope, err)
				}
			}
			if err := svc.SetMember(ctx, shopID, MemberInput{HostUserID: "410112", Status: string(domain.Disabled)}); err != nil {
				t.Fatal(err)
			}
			disabledMerchant := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410112, DataScope: 2, Permissions: []string{"l3dp:shop:view"}})
			if _, err := svc.MyShop(disabledMerchant); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatal("disabled mapping still accessed shop", err)
			}
			if _, err := svc.Shops(readCtx, q); err != nil {
				t.Fatal("business mapping revocation changed explicit host grant", err)
			}
			// A stored platform note must survive internally but never enter the customer projection.
			customerCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410114})
			customerID, err := actor.Customer(customerCtx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: customerID}).Data(do.Customer{Remark: "内部业务备注不可泄露"}).Update(); err != nil {
				t.Fatal(err)
			}
			for _, code := range []string{"test-permission-shop", "test-permission-other"} {
				bound, err := svc.BindShop(customerCtx, code)
				if err != nil || bound.ID != customerID || bound.ShopID != shopID || bound.BoundAt == 0 {
					t.Fatalf("attribution response changed: %+v %v", bound, err)
				}
				payload, err := json.Marshal(bound)
				if err != nil {
					t.Fatal(err)
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(payload, &fields); err != nil {
					t.Fatal(err)
				}
				if _, exists := fields["remark"]; exists {
					t.Fatal("customer binding exposed platform remark")
				}
				if _, exists := fields["hostUserId"]; exists {
					t.Fatal("customer binding exposed host identity")
				}
			}
			customers, err := svc.Customers(readCtx, Query{Page: 1, PageSize: 20, Keyword: "410114"})
			if err != nil || len(customers.Items) != 1 || customers.Items[0].Remark != "内部业务备注不可泄露" {
				t.Fatalf("platform projection lost its internal note: %+v %v", customers, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected transaction result: %v", err)
	}
}
