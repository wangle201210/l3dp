// This file proves numeric storage boundaries and material ordering through rollback-only PostgreSQL writes.

package catalog

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// TestMaterialPrecisionAndOrdering prevents database rounding and proves both catalog modes share stable sorting.
func TestMaterialPrecisionAndOrdering(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, testUsers{}, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback material boundaries")
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 410101, IsSuperAdmin: true, DataScope: 1})
	err = dao.Material.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("boundaries and stable ordering", func(t *testing.T) {
			base := MaterialInput{Code: "test-precision", Name: "精度排序回归", Status: string(domain.Active), Density: "1.240000", PricePerGramFen: "20.123456"}
			for _, values := range [][2]string{
				{"1.2345678", "20.123456"},
				{"1.240000", "20.1234567"},
				{"1.0000000", "20.123456"},
				{"100000000", "20.123456"},
				{"1.240000", "10000000000"},
				{"0.0000001", "20.123456"},
				{"1.240000", "0.0000001"},
			} {
				in := base
				in.Density, in.PricePerGramFen = values[0], values[1]
				if _, err := svc.SaveMaterial(ctx, 0, in); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("invalid numeric pair %v must fail before database access: %v", values, err)
				}
			}
			ids := make([]int64, 0, 3)
			for i, sort := range []int{20, 10, 10} {
				in := base
				in.Code = fmt.Sprintf("test-precision-%d", i)
				in.Sort = sort
				if i == 0 {
					in.Density, in.PricePerGramFen = "99999999.999999", "9999999999.999999"
				}
				if i == 2 {
					in.Density, in.PricePerGramFen = "0.000001", "0.000001"
				}
				id, err := svc.SaveMaterial(ctx, 0, in)
				if err != nil {
					t.Fatal("valid boundary rejected", err)
				}
				ids = append(ids, id)
			}
			query := Query{Page: 1, PageSize: 100, Keyword: base.Name}
			for _, platform := range []bool{true, false} {
				page, err := svc.Materials(ctx, query, platform)
				if err != nil || len(page.Items) != 3 || page.Total != 3 {
					t.Fatalf("platform=%t page %+v: %v", platform, page, err)
				}
				for i, want := range []int64{ids[2], ids[1], ids[0]} {
					if page.Items[i].ID != want {
						t.Fatalf("platform=%t sort position %d: got %d want %d", platform, i, page.Items[i].ID, want)
					}
				}
				if page.Items[0].PricePerGramFen != "0.000001" || page.Items[1].PricePerGramFen != base.PricePerGramFen || page.Items[2].Density != "99999999.999999" {
					t.Fatalf("numeric boundary changed during storage: %+v", page.Items)
				}
			}
			// Invalid updates must preserve both stored value and optimistic version.
			badUpdate := base
			badUpdate.Code, badUpdate.PricePerGramFen = "test-precision-1", "20.1234567"
			if _, err := svc.SaveMaterial(ctx, ids[1], badUpdate); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatal("overprecision update accepted", err)
			}
			page, err := svc.Materials(ctx, query, true)
			if err != nil || page.Items[1].Version != 0 || page.Items[1].PricePerGramFen != base.PricePerGramFen {
				t.Fatalf("invalid update mutated current material: %+v %v", page, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("unexpected transaction result: %v", err)
	}
}

// TestShopCodeReservesScenePrefix rejects codes that cannot produce a real Mini Program code.
func TestShopCodeReservesScenePrefix(t *testing.T) {
	for _, v := range []string{"shop-001", "A_b9", "123"} {
		if !shopCode(v) {
			t.Fatalf("rejected valid code %q", v)
		}
	}
	for _, v := range []string{"", "shop with spaces", "门店一", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		if shopCode(v) {
			t.Fatalf("accepted invalid code %q", v)
		}
	}
}
