// This file verifies authorized persisted review facts on order details using rollback-only PostgreSQL fixtures.

package ordering

import (
	"context"
	"errors"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"lina-plugin-l3dp/backend/internal/service/payment"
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
	actor := bizctxcap.CurrentFromContext(ctx)
	if actor.UserID > 0 && actor.Username == "" {
		actor.Username = "13800000000"
	}
	return actor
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
	svc, err := New(actor, queryModels{}, orderactivity.New(), queryPayments{}, &queryUsers{}, struct{ painting.Service }{})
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

// TestDetailEventNotesByAudience keeps customer-authored and review explanations visible to the customer while internal
// assignment, refund-operations and system reconciliation notes remain platform-only.
func TestDetailEventNotesByAudience(t *testing.T) {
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
	svc, err := New(actor, queryModels{}, orderactivity.New(), queryPayments{}, &queryUsers{}, struct{ painting.Service }{})
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback order event note fixture")
	err = dao.Order.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		var (
			owner    = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 625101, DataScope: 1})
			platform = bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 625102, DataScope: 1, Permissions: []string{"l3dp:orders:read"}})
		)
		customer, err := actor.Customer(owner)
		if err != nil {
			return err
		}
		order, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: "event-note-fixture", CustomerId: customer, ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, IdempotencyKey: "event-note-fixture", RequestHash: strings.Repeat("e", 64)}).InsertAndGetId()
		if err != nil {
			return err
		}
		events := []struct {
			kind    domain.EventType
			actor   domain.ActorType
			note    string
			visible bool
		}{
			{domain.EventCreated, domain.ActorCustomer, "客户下单备注", true},
			{domain.EventReviewRejected, domain.ActorOperator, "壁厚不足，已驳回", true},
			{domain.EventAssigned, domain.ActorOperator, "合作工厂内部说明", false},
			{domain.EventRefundFailed, domain.ActorSystem, "支付平台确认退款失败，请平台人工核对", false},
			{domain.EventRefundAttention, domain.ActorSystem, "请平台核对是否重复退款", false},
			{domain.EventRefundReconciled, domain.ActorOperator, "财务已核实线下处理", false},
		}
		for i, event := range events {
			row := do.OrderEvent{OrderId: order, EventKey: "note-" + string(rune('a'+i)), EventType: event.kind, ToStatus: domain.PendingPayment, ActorType: event.actor, Note: event.note}
			switch event.actor {
			case domain.ActorCustomer:
				row.CustomerId = customer
			case domain.ActorOperator:
				row.OperatorId = "625102"
			}
			if _, err := dao.OrderEvent.Ctx(ctx).Data(row).Insert(); err != nil {
				return err
			}
		}
		check := func(view View, ctx context.Context) {
			detail, err := svc.Get(ctx, order, view)
			if err != nil {
				t.Errorf("%s detail failed: %v", view, err)
				return
			}
			if (view == Customer) != (detail.JSAPIAppID == "wx-test") {
				t.Errorf("unexpected %s payment capability", view)
			}
			notes := make(map[string]string, len(detail.Events))
			for _, event := range detail.Events {
				notes[event.Type] = event.Note
			}
			for _, event := range events {
				expected := event.note
				if view == Customer && !event.visible {
					expected = ""
				}
				if notes[string(event.kind)] != expected {
					t.Errorf("%s view note for %s = %q, want %q", view, event.kind, notes[string(event.kind)], expected)
				}
			}
		}
		check(Customer, owner)
		check(Platform, platform)
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

type queryPayments struct{ payment.Service }

func (queryPayments) JSAPIAppID(context.Context) string { return "wx-test" }
