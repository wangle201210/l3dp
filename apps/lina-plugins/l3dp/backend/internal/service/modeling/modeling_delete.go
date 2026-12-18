// This file handles explicit removal of a customer-owned model without changing orders.

package modeling

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// Delete locks the model before its orders, like retention and checkout. Only
// the plugin archive can be removed. A re-upload keeps the ID but changes version.
func (s *serviceImpl) Delete(ctx context.Context, id int64, version int) error {
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return err
	}
	if id <= 0 || version < 0 {
		return domain.Invalid()
	}
	return dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Model
		key := do.Model{Id: id, CustomerId: cid}
		if err := dao.Model.Ctx(ctx).Where(key).WhereNotNull("archived_at").LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil || !geometry.ValidFormat(row.Extension) {
			return domain.NotFound()
		}
		if row.Version != version || row.ParseStatus == string(domain.Processing) || !ownedArchive(row) {
			return domain.Conflict()
		}
		if err := checkRemovalOrders(ctx, row); err != nil {
			return err
		}
		// Prepare the update before touching storage. A failed deletion rolls it
		// back, unless the storage provider confirms the object is already absent.
		if _, err := dao.Model.Ctx(ctx).Where(key).Data(retiredArchive{Model: do.Model{ArchiveStoragePath: gdb.Raw("NULL"), Version: gdb.Raw("version + 1")}, ArchivedAt: gdb.Raw("NULL")}).Update(); err != nil {
			return domain.Database(err)
		}
		paths := []string{row.ArchiveStoragePath}
		if err := s.storage.DeleteMany(ctx, storagecap.DeleteManyInput{Paths: paths}); err != nil {
			info, checkErr := s.storage.BatchStat(ctx, storagecap.BatchStatInput{Paths: paths})
			if checkErr != nil || info == nil || len(info.MissingPaths) != 1 || info.MissingPaths[0] != row.ArchiveStoragePath {
				return domain.Unavailable(err)
			}
		}
		return nil
	})
}

// checkRemovalOrders serializes with ticket creation and status changes. In
// contrast to expiration, a manual request cannot close a pending order.
func checkRemovalOrders(ctx context.Context, row *entity.Model) error {
	links := dao.OrderItem.Ctx(ctx).Fields("order_id").Where(do.OrderItem{ModelId: row.Id})
	var orders []*entity.Order
	if err := dao.Order.Ctx(ctx).Fields("id,customer_id,status").WhereIn("id", links).OrderAsc("id").LockUpdate().Scan(&orders); err != nil {
		return domain.Database(err)
	}
	if len(orders) == 0 {
		return nil
	}
	for _, order := range orders {
		if order.CustomerId != row.CustomerId {
			return domain.Conflict()
		}
		switch domain.Status(order.Status) {
		case domain.Cancelled, domain.Expired, domain.Refunded, domain.Completed:
		default:
			return bizerr.NewCode(domain.CodeModelInUse)
		}
	}
	tickets, err := dao.ServiceTicket.Ctx(ctx).WhereIn("order_id", links).WhereNot("status", domain.Closed).Exist()
	if err != nil {
		return domain.Database(err)
	}
	if tickets {
		return bizerr.NewCode(domain.CodeModelInUse)
	}
	return nil
}
