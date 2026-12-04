// This file verifies authorized persisted review facts on order details using rollback-only PostgreSQL fixtures.

package ordering

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// queryContext uses only the published request identity projection.
type queryContext struct{}

func (queryContext) Current(ctx context.Context) bizctxcap.CurrentContext {
	return bizctxcap.CurrentFromContext(ctx)
}

// queryAuthorization preserves the real separation of request identity and permission checks.
type queryAuthorization struct{ authz.Service }

func (queryAuthorization) HasPermission(ctx context.Context, permission authz.PermissionKey) (bool, error) {
	actor := bizctxcap.CurrentFromContext(ctx)
	return actor.IsSuperAdmin || slices.Contains(actor.Permissions, string(permission)), nil
}

// BatchHasPermissions mirrors the host snapshot while preserving roleless customer access.
func (s queryAuthorization) BatchHasPermissions(ctx context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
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

// queryModels is an unused dependency for read-only detail projection; this test never requests geometry or quotation.
type queryModels struct{ modeling.Service }

// TestDetailReviewFact verifies false/true/hidden review facts without exposing another customer's order.
func TestDetailReviewFact(t *testing.T) {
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
	actor, err := access.New(queryContext{}, queryAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(actor, queryModels{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback order review detail fixture")
	err = dao.Order.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		var (
			owner = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 625001, DataScope: 1})
			other = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 625002, DataScope: 1})
			now   = time.Now().UTC()
		)
		customer, err := actor.Customer(owner)
		if err != nil {
			return err
		}
		factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: "review-detail-fixture", Name: "订单评价投影工厂", ContactName: "测试", ContactPhone: "13800000000", Address: "测试夹具", Status: domain.Active}).InsertAndGetId()
		if err != nil {
			return err
		}
		order, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: "review-detail-fixture", CustomerId: customer, FactoryId: factory, AssignedAt: &now, ProductionStartedAt: &now, ProductionFinishedAt: &now, Status: domain.Completed, ReviewStatus: domain.ReviewApproved, ReviewedBy: "625003", ReviewedAt: &now, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, PaidAmountFen: 1000, PaidGoodsAmountFen: 1000, PaidAt: &now, CompletedAt: &now, IdempotencyKey: "review-detail-fixture", RequestHash: strings.Repeat("a", 64)}).InsertAndGetId()
		if err != nil {
			return err
		}
		detail, err := svc.Get(owner, order, Customer)
		if err != nil || detail.HasReview {
			t.Errorf("new completed order should have no review: %+v %v", detail, err)
			return rollback
		}
		if _, err = dao.OrderReview.Ctx(ctx).Data(do.OrderReview{OrderId: order, CustomerId: customer, Score: 5, Content: "保留客户首次评价", Visibility: "visible"}).Insert(); err != nil {
			return err
		}
		for _, visibility := range []string{"visible", "hidden"} {
			if _, err = dao.OrderReview.Ctx(ctx).Where(do.OrderReview{OrderId: order}).Data(do.OrderReview{Visibility: visibility}).Update(); err != nil {
				return err
			}
			detail, err = svc.Get(owner, order, Customer)
			if err != nil || !detail.HasReview {
				t.Errorf("persisted %s review should be visible as a fact: %+v %v", visibility, detail, err)
				return rollback
			}
			if _, err = svc.Get(other, order, Customer); err == nil {
				t.Error("review fact must not make another customer's order visible")
				return rollback
			}
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
