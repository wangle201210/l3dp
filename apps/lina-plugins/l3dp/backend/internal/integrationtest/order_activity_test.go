// This file checks real ordering producers, retries and rollback against the independent activity counter.

package integrationtest

import (
	"context"
	"testing"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// activityVersion queries the stored counter; customer JSON deliberately does not expose read-state metadata.
func activityVersion(t *testing.T, ctx context.Context, id int64) int64 {
	t.Helper()
	value, err := dao.Order.Ctx(ctx).Fields("customer_activity_version").Where(do.Order{Id: id}).Value()
	requireNoError(t, err)
	return value.Int64()
}

// TestOrderingCustomerActivity counts only first successful customer actions, excluding platform cancellation and replay.
func TestOrderingCustomerActivity(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		input := f.selection("customer-activity-cancel")
		order, err := f.orders.Place(f.ctx, input)
		requireNoError(t, err)
		_, err = f.orders.Place(f.ctx, input)
		requireNoError(t, err)
		if version := activityVersion(t, f.ctx, order.ID); version != 1 {
			t.Fatalf("place/replay activity=%d", version)
		}
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, order.ID, ordering.Customer))
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, order.ID, ordering.Customer))
		if version := activityVersion(t, f.ctx, order.ID); version != 2 {
			t.Fatalf("cancel/replay activity=%d", version)
		}
		platform, err := f.orders.Place(f.ctx, f.selection("platform-cancel-activity"))
		requireNoError(t, err)
		requireNoError(t, f.orders.CancelUnpaid(f.ctx, platform.ID, ordering.Platform))
		if version := activityVersion(t, f.ctx, platform.ID); version != 1 {
			t.Fatalf("platform action changed customer activity=%d", version)
		}
		paid, _, _ := f.placeAndPay(t, "customer-activity-refund")
		requireNoError(t, f.orders.RequestRefund(f.ctx, paid.ID, "不再需要"))
		requireNoError(t, f.orders.RequestRefund(f.ctx, paid.ID, "不再需要"))
		if version := activityVersion(t, f.ctx, paid.ID); version != 3 {
			t.Fatalf("paid/refund/replay activity=%d", version)
		}
		requireCode(t, f.orders.Progress(f.ctx, order.ID, order.Version, string(domain.Producing)), domain.CodeConflict)
		if version := activityVersion(t, f.ctx, order.ID); version != 2 {
			t.Fatalf("failed action changed activity=%d", version)
		}
	})
}
