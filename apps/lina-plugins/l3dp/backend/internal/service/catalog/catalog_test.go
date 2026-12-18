// This file exercises real PostgreSQL catalog transactions, attribution and address ownership.

package catalog

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// testContext projects identities directly into the official capability context contract.
type testContext struct{}

func (testContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	actor := bizctxcap.CurrentFromContext(ctx)
	if actor.UserID > 0 && actor.Username == "" {
		actor.Username = "13800000000"
	}
	return actor
}

// testAuthorization models the real host's separate authorization capability.
type testAuthorization struct{ authz.Service }

func (testAuthorization) HasPermission(ctx context.Context, key authz.PermissionKey) (bool, error) {
	u := bizctxcap.CurrentFromContext(ctx)
	return u.IsSuperAdmin || slices.Contains(u.Permissions, string(key)), nil
}

// BatchHasPermissions mirrors the host's fixed current-actor permission projection, without granting authority through the shop mapping.
func (s testAuthorization) BatchHasPermissions(ctx context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
	out := make(map[authz.PermissionKey]bool, len(keys))
	for _, key := range keys {
		allowed, err := s.HasPermission(ctx, key)
		if err != nil {
			return nil, err
		}
		out[key] = allowed
	}
	return out, nil
}

// testUsers implements only the host-visible-user check consumed by this component.
type testUsers struct {
	usercap.Service
	unavailable bool
}

func (u testUsers) EnsureVisible(context.Context, []usercap.UserID) error {
	if u.unavailable {
		return domain.Denied()
	}
	return nil
}

// BatchGet leaves missing host profiles opaque for catalog enrichment fixtures.
func (testUsers) BatchGet(context.Context, []usercap.UserID) (*capmodel.BatchResult[*usercap.UserInfo, usercap.UserID], error) {
	return &capmodel.BatchResult[*usercap.UserInfo, usercap.UserID]{Items: map[usercap.UserID]*usercap.UserInfo{}}, nil
}

// testFiles refuses one intentionally invisible ID while keeping all storage operations outside this test.
type testFiles struct{ filecap.Service }

func (testFiles) EnsureVisible(_ context.Context, ids []filecap.FileID) error {
	for _, id := range ids {
		if id == "invisible" {
			return domain.NotFound()
		}
	}
	return nil
}

// configureTestDB targets only the explicitly provisioned development/test database.
func configureTestDB(t *testing.T) {
	t.Helper()
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
}

// TestCatalogLifecycle uses a rollback-only fixture so permanent-binding guards never require bypass cleanup.
func TestCatalogLifecycle(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback catalog fixture")
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410001, IsSuperAdmin: true, DataScope: 1})
	err = dao.Shop.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("lifecycle", func(t *testing.T) {
			shop := ShopInput{Code: "test-shop-one", Name: "第一家打印店", Status: string(domain.Active), CommissionRateBps: 1000}
			s1, err := svc.SaveShop(ctx, 0, shop)
			if err != nil {
				t.Fatal(err)
			}
			shop2 := shop
			shop2.Code = "test-shop-two"
			shop2.Name = "第二家打印店"
			s2, err := svc.SaveShop(ctx, 0, shop2)
			if err != nil {
				t.Fatal(err)
			}
			list, err := svc.Shops(ctx, Query{Page: 1, PageSize: 1, Keyword: "打印店"})
			if err != nil || len(list.Items) != 1 || list.Total < 2 {
				t.Fatalf("pagination: %+v %v", list, err)
			}
			customerCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410003})
			bound, err := svc.BindShop(customerCtx, shop.Code)
			if err != nil || bound.ShopID != s1 {
				t.Fatalf("first bind: %+v %v", bound, err)
			}
			bound, err = svc.BindShop(customerCtx, shop2.Code)
			if err != nil || bound.ShopID != s1 || bound.ShopID == s2 {
				t.Fatalf("rebind: %+v %v", bound, err)
			}
			for _, own := range []string{"410001", " 0410001 "} {
				if err = svc.SetMember(ctx, s1, MemberInput{HostUserID: own, Status: string(domain.Active)}); !bizerr.Is(err, codeShopSelfGrant) {
					t.Fatalf("operator could lock themselves out with %q: %v", own, err)
				}
			}
			if err = svc.SetMember(ctx, s1, MemberInput{HostUserID: "410002", Status: string(domain.Active)}); err != nil {
				t.Fatal(err)
			}
			merchantCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410002, DataScope: 2, Permissions: []string{"l3dp:shop:view"}})
			mine, err := svc.MyShop(merchantCtx)
			if err != nil || mine.ID != s1 {
				t.Fatalf("my shop %+v %v", mine, err)
			}
			// Simulate a completed QR publication while the original edit form remains open.
			if _, err = dao.Shop.Ctx(ctx).Where(do.Shop{Id: s1}).Data(do.Shop{QrcodeFileId: "456"}).Update(); err != nil {
				t.Fatal(err)
			}
			shop.Name = "修改后店名"
			if _, err = svc.SaveShop(ctx, s1, shop); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.SaveShop(ctx, s1, shop); err == nil {
				t.Fatal("stale shop version accepted")
			}
			mine, err = svc.MyShop(merchantCtx)
			if err != nil || mine.QrcodeFileID != "456" || mine.Name != shop.Name {
				t.Fatalf("edit lost concurrent QR publication: %+v %v", mine, err)
			}
			addr := AddressInput{ReceiverName: "测试收件人", ReceiverPhone: "13800000000", Province: "四川", City: "成都", Address: "测试地址", IsDefault: true}
			invalid := addr
			invalid.Address = strings.Repeat("街", 67)
			if _, err := svc.SaveAddress(customerCtx, 0, invalid); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("address exceeding carrier byte limit accepted: %v", err)
			}
			a1, err := svc.SaveAddress(customerCtx, 0, addr)
			if err != nil {
				t.Fatal(err)
			}
			a2, err := svc.SaveAddress(customerCtx, 0, addr)
			if err != nil {
				t.Fatal(err)
			}
			addresses, err := svc.Addresses(customerCtx)
			if err != nil || len(addresses) != 2 {
				t.Fatalf("addresses %+v %v", addresses, err)
			}
			defaults := 0
			for _, a := range addresses {
				if a.IsDefault {
					defaults++
					if a.ID != a2 {
						t.Fatal("old default remained active")
					}
				}
			}
			if defaults != 1 {
				t.Fatal("default address count", defaults)
			}
			other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410004, DataScope: 4})
			if _, err = svc.SaveAddress(other, a1, addr); err == nil {
				t.Fatal("cross-customer address update allowed")
			}
			if err = svc.DeleteAddress(other, a1); err == nil {
				t.Fatal("cross-customer address deletion allowed")
			}
			if _, err = svc.Shops(other, Query{Page: 1, PageSize: 20}); err == nil {
				t.Fatal("customer accessed platform catalog")
			}
			material := MaterialInput{Code: "test-mat", Name: "PLA", Density: "1.24", PricePerGramFen: "20.000000", Status: string(domain.Active), ImageFileID: "invisible"}
			if _, err = svc.SaveMaterial(ctx, 0, material); err == nil {
				t.Fatal("invisible material image accepted")
			}
			material.ImageFileID = ""
			if _, err = svc.SaveMaterial(ctx, 0, material); err != nil {
				t.Fatal(err)
			}
			if err = svc.DeleteShop(ctx, s1); !bizerr.Is(err, codeShopActiveMembers) {
				t.Fatalf("deleted a shop with an active member: %v", err)
			}
			// A deleted host user cannot be looked up. Only the existing, exact membership can be revoked.
			afterDeletion, err := New(actor, testUsers{unavailable: true}, testFiles{})
			if err != nil {
				t.Fatal(err)
			}
			revoke := MemberInput{HostUserID: "410002", Status: string(domain.Disabled)}
			if err = afterDeletion.SetMember(ctx, s1, revoke); err != nil {
				t.Fatal("host deletion prevented membership revocation", err)
			}
			if err = afterDeletion.SetMember(ctx, s1, MemberInput{HostUserID: revoke.HostUserID, Status: string(domain.Active)}); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatal("reactivated an invisible host user", err)
			}
			if err = afterDeletion.SetMember(ctx, s2, revoke); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatal("cross-shop revocation did not hide unrelated membership", err)
			}
			if err = svc.SetMember(ctx, s1, MemberInput{HostUserID: "410007", Status: string(domain.Disabled)}); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatal("created a nonexistent membership on revocation", err)
			}
			if err = svc.DeleteShop(ctx, s1); err != nil {
				t.Fatal(err)
			}
			bound, err = svc.BindShop(customerCtx, shop2.Code)
			if err != nil || bound.ShopID != s1 {
				t.Fatalf("soft deletion released attribution %+v %v", bound, err)
			}
			if _, err = svc.MyShop(merchantCtx); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatalf("revoked member still has access: %v", err)
			}

			// Existing deleted shops retain historical access until explicitly revoked.
			legacyMember := MemberInput{HostUserID: "410005", Status: string(domain.Active)}
			legacyCtx := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 410005, DataScope: 2, Permissions: []string{"l3dp:shop:view"}})
			if err = svc.SetMember(ctx, s2, legacyMember); err != nil {
				t.Fatal(err)
			}
			if _, err = dao.Shop.Ctx(ctx).Where(do.Shop{Id: s2}).Delete(); err != nil {
				t.Fatal(err)
			}
			mine, err = svc.MyShop(legacyCtx)
			if err != nil || mine.ID != s2 {
				t.Fatal("stopped shop historical access lost", err)
			}
			if err = svc.SetMember(ctx, s2, MemberInput{HostUserID: "410005", Status: string(domain.Disabled)}); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.MyShop(legacyCtx); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatalf("revoked historical member still has access: %v", err)
			}
			if err = svc.SetMember(ctx, s2, legacyMember); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatalf("reactivated deleted shop member: %v", err)
			}
			if err = svc.SetMember(ctx, s2, MemberInput{HostUserID: "410006", Status: string(domain.Disabled)}); !bizerr.Is(err, domain.CodeNotFound) {
				t.Fatalf("created a new disabled mapping for a deleted shop: %v", err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected transaction result: %v", err)
	}
}
