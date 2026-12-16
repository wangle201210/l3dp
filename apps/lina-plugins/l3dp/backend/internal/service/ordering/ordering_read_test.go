// This file verifies account isolation, observed-version cursors and database-wide unread ordering in rollback-only PostgreSQL fixtures.

package ordering

import (
	"context"
	"encoding/json"
	"errors"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// queryUsers records user batches so duplicate or out-of-scope lookups fail the list test.
type queryUsers struct {
	usercap.Service
	batches [][]usercap.UserID
}

// BatchGet exposes a username distinct from both the nickname and customer ID.
func (u *queryUsers) BatchGet(_ context.Context, ids []usercap.UserID) (*capmodel.BatchResult[*usercap.UserInfo, usercap.UserID], error) {
	u.batches = append(u.batches, slices.Clone(ids))
	return &capmodel.BatchResult[*usercap.UserInfo, usercap.UserID]{Items: map[usercap.UserID]*usercap.UserInfo{"882003": {Username: "order_owner", Nickname: "客户昵称"}}}, nil
}

// unreadFixture carries only current-test order IDs and published account contexts.
type unreadFixture struct {
	ctx           context.Context
	users         *queryUsers
	service       Service
	activity      orderactivity.Service
	operator      context.Context
	otherOperator context.Context
	merchant      context.Context
	otherMember   context.Context
	otherShop     context.Context
	owner         context.Context
	ids           []int64
}

// readSnapshotAccess observes the actual database snapshot before injecting a concurrent read in another transaction.
type readSnapshotAccess struct {
	access.Service
	duringRead func(context.Context) error
}

// User keeps the original identity while exercising a concurrent change after list authorization has taken its snapshot.
func (s readSnapshotAccess) User(ctx context.Context) (string, error) {
	if err := s.duringRead(ctx); err != nil {
		return "", err
	}
	return s.Service.User(ctx)
}

// withUnreadFixture restores the DB configuration and rolls back even when a subtest exits with Fatal.
func withUnreadFixture(t *testing.T, run func(*testing.T, unreadFixture)) {
	t.Helper()
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test_order_unread?sslmode=disable"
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
	rollback := gerror.New("rollback unread fixture")
	err := dao.Order.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("rollback-only", func(t *testing.T) {
			actor, err := access.New(queryContext{}, queryAuthorization{})
			if err != nil {
				t.Fatal(err)
			}
			activity := orderactivity.New()
			users := &queryUsers{}
			svc, err := New(actor, queryModels{}, activity, struct{ payment.Service }{}, users, struct{ painting.Service }{})
			if err != nil {
				t.Fatal(err)
			}
			f := unreadFixture{users: users, ctx: ctx, service: svc, activity: activity}
			f.operator = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 882001, DataScope: 1, Permissions: []string{"l3dp:orders:read"}})
			f.otherOperator = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 882002, DataScope: 1, Permissions: []string{"l3dp:orders:read"}})
			f.owner = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 882003, DataScope: 1})
			customer, err := actor.Customer(f.owner)
			if err != nil {
				t.Fatal(err)
			}
			shop, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: "unread-shop", Name: "未阅隔离测试门店"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			otherShop, err := dao.Shop.Ctx(ctx).Data(do.Shop{Code: "unread-other-shop", Name: "另一门店"}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			bound := time.Now().UTC()
			if _, err = dao.Customer.Ctx(ctx).Where(do.Customer{Id: customer}).Data(do.Customer{ShopId: shop, BoundAt: &bound}).Update(); err != nil {
				t.Fatal(err)
			}
			for i, shopID := range []int64{shop, shop, otherShop} {
				uid := 882011 + i
				if _, err = dao.ShopUser.Ctx(ctx).Data(do.ShopUser{ShopId: shopID, HostUserId: strconv.Itoa(uid), Status: domain.Active}).Insert(); err != nil {
					t.Fatal(err)
				}
				user := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: uid, DataScope: 1, Permissions: []string{"l3dp:shop:view"}})
				switch i {
				case 0:
					f.merchant = user
				case 1:
					f.otherMember = user
				case 2:
					f.otherShop = user
				}
			}
			for i := range 6 {
				data := do.Order{OrderNo: "unread-" + strconv.Itoa(i), CustomerId: customer, ShopId: shop, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, IdempotencyKey: "unread-" + strconv.Itoa(i), RequestHash: strings.Repeat("a", 64)}
				if i == 3 {
					now := time.Now().UTC()
					data.Status = domain.Cancelled
					data.CancelledAt = &now
				}
				id, err := dao.Order.Ctx(ctx).Data(data).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				f.ids = append(f.ids, id)
			}
			run(t, f)
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// TestOrderCustomerUsername checks one host lookup per page and omission on non-platform routes.
func TestOrderCustomerUsername(t *testing.T) {
	withUnreadFixture(t, func(t *testing.T, f unreadFixture) {
		q := Query{Page: 1, PageSize: 10}
		page, err := f.service.List(f.operator, q, Platform)
		if err != nil || len(page.Items) != 6 {
			t.Fatalf("platform page: %d %v", len(page.Items), err)
		}
		for _, row := range page.Items {
			if row.CustomerUsername != "order_owner" {
				t.Fatalf("wrong username %q", row.CustomerUsername)
			}
		}
		for _, actor := range []struct {
			ctx  context.Context
			view View
		}{{f.merchant, Merchant}, {f.owner, Customer}} {
			page, err = f.service.List(actor.ctx, q, actor.view)
			if err != nil || len(page.Items) != 6 {
				t.Fatalf("scoped page: %d %v", len(page.Items), err)
			}
			encoded, err := json.Marshal(page)
			if err != nil || strings.Contains(string(encoded), "customerUsername") {
				t.Fatalf("unexpected username in %v page: %v", actor.view, err)
			}
		}
		if len(f.users.batches) != 1 || !slices.Equal(f.users.batches[0], []usercap.UserID{"882003"}) {
			t.Fatalf("unexpected account batches: %v", f.users.batches)
		}
	})
}

// TestUnreadGlobalSortAndIsolation proves full-result pagination, independent accounts and side-effect-free GETs.
func TestUnreadGlobalSortAndIsolation(t *testing.T) {
	withUnreadFixture(t, func(t *testing.T, f unreadFixture) {
		for _, index := range []int{0, 2, 4} {
			if err := f.activity.Record(f.ctx, f.ids[index]); err != nil {
				t.Fatal(err)
			}
		}
		expected := []int64{f.ids[4], f.ids[2], f.ids[0], f.ids[5], f.ids[3], f.ids[1]}
		for page := range 3 {
			result, err := f.service.List(f.operator, Query{Page: page + 1, PageSize: 2}, Platform)
			if err != nil {
				t.Fatal(err)
			}
			if result.Total != 6 || result.HasUnread == nil || !*result.HasUnread {
				t.Fatalf("bad summary: %+v", result)
			}
			for i, item := range result.Items {
				if item.ID != expected[page*2+i] {
					t.Fatalf("page %d: %+v", page, result.Items)
				}
				if item.HasUnread == nil || item.CustomerActivityVersion == nil {
					t.Fatal("operator metadata missing")
				}
			}
			if len(result.Items) != 2 {
				t.Fatalf("page size: %+v", result)
			}
		}
		filtered, err := f.service.List(f.operator, Query{Page: 1, PageSize: 10, Status: string(domain.Cancelled)}, Platform)
		if err != nil || len(filtered.Items) != 1 || filtered.Items[0].ID != f.ids[3] {
			t.Fatalf("filtered: %+v %v", filtered, err)
		}
		for _, bucket := range filtered.StatusCounts {
			if bucket.Status == string(domain.PendingPayment) && (bucket.HasUnread == nil || !*bucket.HasUnread) {
				t.Fatal("state buckets lost unread flags when another status selected")
			}
		}
		for range 2 {
			if _, err := f.service.Get(f.operator, f.ids[0], Platform); err != nil {
				t.Fatal(err)
			}
		}
		count, err := dao.OrderRead.Ctx(f.ctx).Count()
		if err != nil || count != 0 {
			t.Fatalf("GET wrote read state: %d %v", count, err)
		}
		if err = f.service.MarkRead(f.operator, f.ids[0], 1, Platform); err != nil {
			t.Fatal(err)
		}
		for _, actor := range []struct {
			ctx    context.Context
			view   View
			unread bool
		}{{f.operator, Platform, false}, {f.otherOperator, Platform, true}, {f.merchant, Merchant, true}, {f.otherMember, Merchant, true}} {
			detail, err := f.service.Get(actor.ctx, f.ids[0], actor.view)
			if err != nil || detail.Order.HasUnread == nil || *detail.Order.HasUnread != actor.unread {
				t.Fatalf("read isolation: %+v %v", detail, err)
			}
		}
		if err = f.service.MarkRead(f.merchant, f.ids[0], 1, Merchant); err != nil {
			t.Fatal(err)
		}
		// Cross-end cursors are independent: a merchant read cannot clear the platform's same-order dot.
		adminPage, err := f.service.List(f.otherOperator, Query{Page: 1, PageSize: 10, Keyword: "unread-0"}, Platform)
		if err != nil || len(adminPage.Items) != 1 || !*adminPage.Items[0].HasUnread || !*adminPage.HasUnread {
			t.Fatalf("merchant read cleared admin order/tab: %+v %v", adminPage, err)
		}
		if unread, err := f.service.Unread(f.otherOperator, Platform); err != nil || !unread {
			t.Fatalf("merchant read cleared admin global dot: %v %v", unread, err)
		}
		if err = f.service.MarkRead(f.otherOperator, f.ids[0], 1, Platform); err != nil {
			t.Fatal(err)
		}
		member, err := f.service.Get(f.otherMember, f.ids[0], Merchant)
		if err != nil || !*member.Order.HasUnread {
			t.Fatal("merchant/admin read cleared another member")
		}
		if err = f.service.MarkRead(f.otherShop, f.ids[0], 1, Merchant); err == nil {
			t.Fatal("other store could mark read")
		}
		if unread, err := f.service.Unread(f.otherShop, Merchant); err != nil || unread {
			t.Fatalf("other store unread leaked: %v %v", unread, err)
		}
		if err = f.service.MarkRead(f.owner, f.ids[0], 1, Customer); err == nil {
			t.Fatal("customer got operator read state access")
		}
		detail, err := f.service.Get(f.owner, f.ids[0], Customer)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(detail)
		if err != nil || strings.Contains(string(encoded), "hasUnread") || strings.Contains(string(encoded), "customerActivityVersion") {
			t.Fatalf("H5 metadata leak: %s %v", encoded, err)
		}
	})
}

// TestObservedReadAndRollback prevents stale reads from consuming unseen activity or changing commercial versions.
func TestObservedReadAndRollback(t *testing.T) {
	withUnreadFixture(t, func(t *testing.T, f unreadFixture) {
		id := f.ids[0]
		if err := f.activity.Record(f.ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := f.service.MarkRead(f.operator, id, 1, Platform); err != nil {
			t.Fatal(err)
		}
		if err := f.activity.Record(f.ctx, id); err != nil {
			t.Fatal(err)
		}
		for _, version := range []int64{1, 0} {
			if err := f.service.MarkRead(f.operator, id, version, Platform); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.service.MarkRead(f.operator, id, 3, Platform); err == nil {
			t.Fatal("future activity version accepted")
		}
		detail, err := f.service.Get(f.operator, id, Platform)
		if err != nil || !*detail.Order.HasUnread || *detail.Order.CustomerActivityVersion != 2 || detail.Order.Version != 0 {
			t.Fatalf("stale cursor swallowed activity: %+v %v", detail, err)
		}
		var cursor *entity.OrderRead
		if err = dao.OrderRead.Ctx(f.ctx).Where(do.OrderRead{UserId: "882001", OrderId: id}).Scan(&cursor); err != nil || cursor.SeenVersion != 1 {
			t.Fatalf("cursor regressed: %+v %v", cursor, err)
		}
		rollback := gerror.New("business rollback")
		err = dao.Order.Transaction(f.ctx, func(ctx context.Context, _ gdb.TX) error {
			if err := f.activity.Record(ctx, id); err != nil {
				return err
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatal(err)
		}
		detail, err = f.service.Get(f.operator, id, Platform)
		if err != nil || *detail.Order.CustomerActivityVersion != 2 {
			t.Fatalf("rolled back activity survived: %+v %v", detail, err)
		}
		if err = f.service.MarkRead(f.operator, id, 2, Platform); err != nil {
			t.Fatal(err)
		}
		unread, err := f.service.Unread(f.operator, Platform)
		if err != nil || unread {
			t.Fatalf("read flag did not clear: %v %v", unread, err)
		}
		if err = f.activity.Record(t.Context(), id); err == nil {
			t.Fatal("counter accepted missing business transaction")
		}
	})
}

// TestConcurrentReadAndActivity uses distinct database transactions, not concurrent calls sharing a rollback fixture connection.
func TestConcurrentReadAndActivity(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test_order_unread?sslmode=disable"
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
	code, err := domain.Number("U")
	if err != nil {
		t.Fatal(err)
	}
	customer, err := dao.Customer.Ctx(t.Context()).Data(do.Customer{HostUserId: code}).InsertAndGetId()
	if err != nil {
		t.Fatal(err)
	}
	var orderID int64
	t.Cleanup(func() {
		err := dao.Order.Transaction(context.WithoutCancel(t.Context()), func(ctx context.Context, _ gdb.TX) error {
			if orderID > 0 {
				if _, err := dao.OrderRead.Ctx(ctx).Where(do.OrderRead{OrderId: orderID}).Delete(); err != nil {
					return err
				}
				if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: orderID}).Delete(); err != nil {
					return err
				}
			}
			_, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: customer}).Delete()
			return err
		})
		if err != nil {
			t.Error(err)
		}
	})
	orderID, err = dao.Order.Ctx(t.Context()).Data(do.Order{OrderNo: code, CustomerId: customer, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, IdempotencyKey: code, RequestHash: strings.Repeat("a", 64), CustomerActivityVersion: 1}).InsertAndGetId()
	if err != nil {
		t.Fatal(err)
	}
	actor, err := access.New(queryContext{}, queryAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	activity := orderactivity.New()
	svc, err := New(actor, queryModels{}, activity, struct{ payment.Service }{}, &queryUsers{}, struct{ painting.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	operator := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 882100, DataScope: 1, Permissions: []string{"l3dp:orders:read"}})
	var group sync.WaitGroup
	errors := make(chan error, 2)
	group.Go(func() {
		errors <- dao.Order.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error { return activity.Record(ctx, orderID) })
	})
	group.Go(func() { errors <- svc.MarkRead(operator, orderID, 1, Platform) })
	group.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	detail, err := svc.Get(operator, orderID, Platform)
	if err != nil || !*detail.Order.HasUnread || *detail.Order.CustomerActivityVersion != 2 || detail.Order.Version != 0 {
		t.Fatalf("racing old read consumed fresh activity: %+v %v", detail, err)
	}
	reader, err := New(readSnapshotAccess{Service: actor, duringRead: func(ctx context.Context) error {
		level, err := dao.Order.DB().GetValue(ctx, "SHOW transaction_isolation")
		if err != nil {
			return err
		}
		readOnly, err := dao.Order.DB().GetValue(ctx, "SHOW transaction_read_only")
		if err != nil {
			return err
		}
		if level.String() != "repeatable read" || readOnly.String() != "on" {
			return gerror.New("list did not establish a repeatable read-only snapshot")
		}
		return svc.MarkRead(operator, orderID, 2, Platform)
	}}, queryModels{}, activity, struct{ payment.Service }{}, &queryUsers{}, struct{ painting.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	page, err := reader.List(operator, Query{Page: 1, PageSize: 2, Keyword: code}, Platform)
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != orderID || !*page.Items[0].HasUnread || !*page.HasUnread {
		t.Fatalf("list segments did not preserve their original snapshot: %+v %v", page, err)
	}
	detail, err = svc.Get(operator, orderID, Platform)
	if err != nil || *detail.Order.HasUnread {
		t.Fatalf("concurrent writer was not committed outside the read snapshot: %+v %v", detail, err)
	}
}
