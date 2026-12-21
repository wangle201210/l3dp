// These tests use isolated PostgreSQL fixtures for role, version and state protections.

package ordering

import (
	"context"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// TestExpectedShipment verifies set, edit, clear and state changes without changing financial facts.
func TestExpectedShipment(t *testing.T) {
	withUnreadFixture(t, func(t *testing.T, f unreadFixture) {
		id := f.ids[0]
		writer := bizctxcap.WithCurrentContext(f.ctx, bizctxcap.CurrentContext{UserID: 882001, DataScope: 1, Permissions: []string{"l3dp:orders:write", "l3dp:orders:read"}})
		at := time.Now().UTC().Truncate(time.Minute).Add(48 * time.Hour).UnixMilli()
		for _, ctx := range []context.Context{f.owner, f.merchant, f.operator} {
			if err := f.service.SetExpectedShipment(ctx, id, 0, at); !bizerr.Is(err, domain.CodeDenied) {
				t.Fatalf("nonwriter: %v", err)
			}
		}
		for _, stamp := range []int64{-1, at + 1, at - 72*time.Hour.Milliseconds()} {
			if err := f.service.SetExpectedShipment(writer, id, 0, stamp); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("bad time: %v", err)
			}
		}
		if err := f.service.SetExpectedShipment(writer, f.ids[3], 0, at); !bizerr.Is(err, domain.CodeConflict) {
			t.Fatalf("cancelled: %v", err)
		}
		if _, err := f.service.Get(f.otherShop, id, Merchant); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatalf("unrelated shop: %v", err)
		}
		for i, stamp := range []int64{at, at + time.Minute.Milliseconds(), 0} {
			if err := f.service.SetExpectedShipment(writer, id, i, stamp); err != nil {
				t.Fatal(err)
			}
			if err := f.service.SetExpectedShipment(writer, id, i, 0); !bizerr.Is(err, domain.CodeConflict) {
				t.Fatal("stale edit", err)
			}
			if err := f.service.SetExpectedShipment(writer, id, i+1, stamp); err != nil {
				t.Fatal(err)
			}
			for _, who := range []struct {
				ctx  context.Context
				view View
			}{{writer, Platform}, {f.owner, Customer}, {f.merchant, Merchant}} {
				detail, err := f.service.Get(who.ctx, id, who.view)
				if err != nil {
					t.Fatal(err)
				}
				o := detail.Order
				if o.ExpectedShipAt != stamp || o.Version != i+1 || o.Status != string(domain.PendingPayment) || o.TotalAmountFen != 1000 || o.HasUnread != nil && *o.HasUnread {
					t.Fatalf("unexpected order projection: %+v", o)
				}
				if who.view == Platform && len(detail.Events) != i+1 || who.view != Platform && len(detail.Events) != 0 {
					t.Fatalf("wrong event scope: %+v", detail.Events)
				}
				page, err := f.service.List(who.ctx, Query{Page: 1, PageSize: 10}, who.view)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, item := range page.Items {
					if item.ID == id {
						found = item.ExpectedShipAt == stamp
					}
				}
				if !found {
					t.Fatalf("list missing estimate for %s", who.view)
				}
			}
		}
		exists, err := dao.Order.Ctx(f.ctx).Where(do.Order{Id: id}).WhereNull("expected_ship_at").Exist()
		if err != nil || !exists {
			t.Fatal("clear must store NULL", err)
		}
	})
}

// TestExpectedShipmentStages keeps the estimate distinct from shipment and terminal states.
func TestExpectedShipmentStages(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Minute)
	for _, status := range []domain.Status{domain.PendingPainting, domain.PendingPayment, domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment, domain.Shipped, domain.Completed, domain.Cancelled, domain.Expired, domain.Refunding, domain.Refunded} {
		visible := false
		switch status {
		case domain.PendingPainting, domain.PendingPayment, domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment:
			visible = true
		}
		row := &entity.Order{Status: string(status), ExpectedShipAt: &at, CreatedAt: &at}
		if (project(row, Customer).ExpectedShipAt != 0) != visible || acceptsEstimate(row.Status) != visible {
			t.Fatalf("wrong visibility: %s", status)
		}
	}
}
