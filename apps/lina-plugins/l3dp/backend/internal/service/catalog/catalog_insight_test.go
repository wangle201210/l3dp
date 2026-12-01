// This file verifies page-scoped customer profiles and factory queues are assembled through set queries and one user batch.

package catalog

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// projectionUsers returns one visible nickname and deliberately withholds the other host profile.
type projectionUsers struct {
	testUsers
	calls int
	ids   []usercap.UserID
}

func (s *projectionUsers) BatchGet(_ context.Context, ids []usercap.UserID) (*capmodel.BatchResult[*usercap.UserInfo, usercap.UserID], error) {
	s.calls++
	s.ids = slices.Clone(ids)
	return &capmodel.BatchResult[*usercap.UserInfo, usercap.UserID]{Items: map[usercap.UserID]*usercap.UserInfo{"730010": {ID: "730010", Nickname: "可见昵称"}}}, nil
}

// TestCatalogOperatingProjections verifies no profile copy or per-row lookup is needed for business summaries.
func TestCatalogOperatingProjections(t *testing.T) {
	configureTestDB(t)
	actor, err := access.New(testContext{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	users := &projectionUsers{}
	svc, err := New(actor, users, testFiles{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 730001, IsSuperAdmin: true, DataScope: 1})
	rollback := gerror.New("rollback catalog projection fixture")
	err = dao.Factory.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("current page projections", func(t *testing.T) {
			now := time.Now().UTC()
			customers := make([]int64, 0, 2)
			for i := range 2 {
				id, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(730010 + i), RegisteredAt: &now}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				customers = append(customers, id)
			}
			factories := make([]int64, 0, 2)
			for i := range 2 {
				id, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: "catalog-projection-" + strconv.Itoa(i), Name: "投影工厂", ContactName: "取件人", ContactPhone: "13800000000", Address: "取件地址"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				factories = append(factories, id)
			}
			for i, status := range []domain.Status{domain.PendingProduction, domain.Producing, domain.PendingShipment, domain.Completed} {
				key := "catalog-projection-" + strconv.Itoa(i)
				in := do.Order{OrderNo: key, CustomerId: customers[0], FactoryId: factories[0], AssignedAt: &now, Status: status, ReviewStatus: domain.ReviewApproved, ReviewedBy: "730001", ReviewedAt: &now, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, PaidAmountFen: 1000, PaidGoodsAmountFen: 1000, PaidAt: &now, IdempotencyKey: key, RequestHash: strings.Repeat("a", 64)}
				if i > 0 {
					in.ProductionStartedAt = &now
				}
				if i > 1 {
					in.ProductionFinishedAt = &now
				}
				if status == domain.Completed {
					in.CompletedAt = &now
				}
				if _, err := dao.Order.Ctx(ctx).Data(in).Insert(); err != nil {
					t.Fatal(err)
				}
			}
			page, err := svc.Customers(ctx, Query{Page: 1, PageSize: 100, Keyword: "73001"})
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Items) != 2 || users.calls != 1 || len(users.ids) != 2 {
				t.Fatalf("profile lookup was not page-batched: %+v calls=%d ids=%v", page, users.calls, users.ids)
			}
			for _, item := range page.Items {
				if item.RegisteredAt != now.UnixMilli() {
					t.Fatalf("registration milliseconds changed: %+v", item)
				}
				if item.HostUserID == "730010" && (item.Nickname != "可见昵称" || item.OrdersCount != 4 || item.PaidGoodsAmountFen != 4000 || item.LastOrderAt == 0) {
					t.Fatalf("customer facts missing: %+v", item)
				}
				if item.HostUserID == "730011" && (item.Nickname != "" || item.OrdersCount != 0 || item.PaidGoodsAmountFen != 0 || item.LastOrderAt != 0) {
					t.Fatalf("invisible or unrelated user leaked: %+v", item)
				}
			}
			factoryPage, err := svc.Factories(ctx, Query{Page: 1, PageSize: 100, Keyword: "投影工厂"})
			if err != nil {
				t.Fatal(err)
			}
			if len(factoryPage.Items) != 2 {
				t.Fatal("unexpected factory page", factoryPage)
			}
			for _, item := range factoryPage.Items {
				if item.ID == factories[0] && (item.PendingProductionCount != 1 || item.ProducingCount != 1 || item.PendingShipmentCount != 1) {
					t.Fatalf("active queue facts missing: %+v", item)
				}
				if item.ID == factories[1] && (item.PendingProductionCount != 0 || item.ProducingCount != 0 || item.PendingShipmentCount != 0) {
					t.Fatalf("factory loads leaked across IDs: %+v", item)
				}
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
