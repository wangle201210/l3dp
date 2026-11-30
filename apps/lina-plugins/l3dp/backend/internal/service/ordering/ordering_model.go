// This file authorizes original-model review by the order and its exact item before exposing a plugin-scoped archive reference to the binary controller.

package ordering

import (
	"context"
	"strconv"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// ReviewModel performs a fixed set of indexed membership queries; no caller can supply a storage path.
func (s *serviceImpl) ReviewModel(ctx context.Context, orderID, itemID int64) (ModelArchive, error) {
	m, err := s.scope(ctx, Platform)
	if err != nil {
		return ModelArchive{}, err
	}
	count, err := m.Where(do.Order{Id: orderID}).Count()
	if err != nil {
		return ModelArchive{}, domain.Database(err)
	}
	if count != 1 {
		return ModelArchive{}, domain.NotFound()
	}
	var item *entity.OrderItem
	if err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{Id: itemID, OrderId: orderID}).Scan(&item); err != nil {
		return ModelArchive{}, domain.Database(err)
	}
	if item == nil {
		return ModelArchive{}, domain.NotFound()
	}
	var model *entity.Model
	if err := dao.Model.Ctx(ctx).Where(do.Model{Id: item.ModelId}).Scan(&model); err != nil {
		return ModelArchive{}, domain.Database(err)
	}
	if model == nil || model.ArchiveStoragePath == "" || model.ArchivedAt == nil {
		return ModelArchive{}, domain.NotFound()
	}
	return ModelArchive{StoragePath: model.ArchiveStoragePath, Filename: "model-" + strconv.FormatInt(model.Id, 10) + "." + model.Extension, SizeBytes: model.SizeBytes}, nil
}
