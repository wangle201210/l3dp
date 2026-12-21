// Shipment estimates are maintained by platform staff. They never advance the actual production or shipping state.

package ordering

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// acceptsEstimate is shared by every projection and the locked update.
func acceptsEstimate(status string) bool {
	switch domain.Status(status) {
	case domain.PendingPainting, domain.PendingPayment, domain.PendingReview, domain.PendingProduction, domain.Producing, domain.PendingShipment:
		return true
	default:
		return false
	}
}

// shipmentEstimateWrite overrides the nullable timestamp to distinguish an explicit SQL NULL
// from an omitted *time.Time in GoFrame's generated DO.
type shipmentEstimateWrite struct {
	do.Order
	ExpectedShipAt any `orm:"expected_ship_at"`
}

// SetExpectedShipment records the deadline and its operator atomically. Customer activity is unchanged.
func (s *serviceImpl) SetExpectedShipment(ctx context.Context, id int64, version int, expectedShipAt int64) error {
	actor, err := s.access.Operator(ctx, "l3dp:orders:write")
	if err != nil {
		return err
	}
	if id <= 0 || version < 0 || expectedShipAt < 0 || expectedShipAt%time.Minute.Milliseconds() != 0 || time.UnixMilli(expectedShipAt).UTC().Year() > 9999 {
		return domain.Invalid()
	}
	return dao.Order.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		row, err := locked(ctx, id)
		if err != nil {
			return err
		}
		if row.Version != version || !acceptsEstimate(row.Status) {
			return domain.Conflict()
		}
		if expectedShipAt != 0 && expectedShipAt <= time.Now().UnixMilli() {
			return domain.Invalid()
		}
		if domain.Milli(row.ExpectedShipAt) == expectedShipAt {
			return nil
		}
		change := shipmentEstimateWrite{Order: do.Order{Version: gdb.Raw("version + 1")}, ExpectedShipAt: gdb.Raw("NULL")}
		note := "已清除预计发货时间"
		if expectedShipAt > 0 {
			at := time.UnixMilli(expectedShipAt).UTC()
			change.ExpectedShipAt = at
			note = "预计" + at.In(time.FixedZone("CST", 8*3600)).Format("2006年1月2日 15:04") + "前发出（北京时间）"
		}
		affected, err := dao.Order.Ctx(ctx).Where(do.Order{Id: id, Version: version}).Data(change).UpdateAndGetAffected()
		if err != nil {
			return domain.Database(err)
		}
		if affected != 1 {
			return domain.Conflict()
		}
		return recordUpdate(ctx, row, change.Order, domain.EventExpectedShipment, note, 0, actor)
	})
}
