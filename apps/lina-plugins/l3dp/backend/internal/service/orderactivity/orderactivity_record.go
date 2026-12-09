// This file atomically advances activity within the caller's business transaction, independently from the commercial lock version.

package orderactivity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// Record shares the order row lock with fulfillment and read-state writes; replay decisions remain with each business owner.
func (s *serviceImpl) Record(ctx context.Context, orderID int64) error {
	if orderID <= 0 || gdb.TXFromCtx(ctx, dao.Order.Group()) == nil {
		return domain.Invalid()
	}
	result, err := dao.Order.Ctx(ctx).Where(do.Order{Id: orderID}).
		Data(do.Order{CustomerActivityVersion: gdb.Raw("customer_activity_version + 1")}).Update()
	if err != nil {
		return domain.Database(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if count != 1 {
		return domain.NotFound()
	}
	return nil
}
