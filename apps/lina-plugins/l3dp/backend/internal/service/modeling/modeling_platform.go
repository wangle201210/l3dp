// This file exposes bounded platform parsing inspection and versioned manual recovery without changing source archives or commercial snapshots.

package modeling

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// ListForCustomer authorizes platform scope before any existence or model query; count and page reads stay fixed in number.
func (s *serviceImpl) ListForCustomer(ctx context.Context, customerID int64, page, pageSize int) (PlatformPage, error) {
	if _, err := s.access.Operator(ctx, "l3dp:customers:read"); err != nil {
		return PlatformPage{}, err
	}
	if customerID <= 0 || page < 1 || pageSize < 1 || pageSize > 100 {
		return PlatformPage{}, domain.Invalid()
	}
	count, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: customerID}).Count()
	if err != nil {
		return PlatformPage{}, domain.Database(err)
	}
	if count != 1 {
		return PlatformPage{}, domain.NotFound()
	}
	var rows []*entity.Model
	m := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: customerID}).WhereNotNull("archived_at").WhereIn("extension", []geometry.Format{geometry.STL, geometry.STP, geometry.STEP})
	total, err := m.Count()
	if err != nil {
		return PlatformPage{}, domain.Database(err)
	}
	if err = m.OrderDesc(dao.Model.Columns().Id).Page(page, pageSize).Scan(&rows); err != nil {
		return PlatformPage{}, domain.Database(err)
	}
	out := PlatformPage{Items: make([]PlatformModel, 0, len(rows)), Total: total}
	for _, row := range rows {
		model, err := modelProjection(row)
		if err != nil {
			return PlatformPage{}, err
		}
		out.Items = append(out.Items, PlatformModel{Model: model, Version: row.Version, AttemptCount: row.AttemptCount, SourceFailureCount: row.SourceFailureCount, NextActionAt: domain.Milli(row.NextActionAt)})
	}
	return out, nil
}

// Reparse resets only an explicitly failed/deferred model under its version, retaining content identity and every existing order snapshot.
func (s *serviceImpl) Reparse(ctx context.Context, id int64, version int) error {
	if _, err := s.access.Operator(ctx, "l3dp:orders:review"); err != nil {
		return err
	}
	if id <= 0 || version < 0 {
		return domain.Invalid()
	}
	err := dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Model
		if err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).WhereNotNull("archived_at").LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil {
			return domain.NotFound()
		}
		if !geometry.ValidFormat(row.Extension) {
			return domain.Invalid()
		}
		if row.Version != version || (row.ParseStatus != string(domain.Failed) && (row.ParseStatus != string(domain.ReviewPending) || row.ParseError == "")) {
			return domain.Conflict()
		}
		linked, err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{ModelId: id}).Count()
		if err != nil {
			return domain.Database(err)
		}
		if linked != 0 {
			return domain.Conflict()
		}
		now := time.Now().UTC()
		result, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id, Version: version, ParseStatus: row.ParseStatus}).Data(correctedModelData{
			Model:    do.Model{ParseStatus: domain.ReviewPending, ParseVersion: "", ParseError: "", BaseMetrics: "{}", PreviewFileId: gdb.Raw("NULL"), AttemptCount: 0, SourceFailureCount: 0, NextActionAt: &now, Version: gdb.Raw("version + 1")},
			ParsedAt: gdb.Raw("NULL"), LastAttemptAt: gdb.Raw("NULL"),
		}).Update()
		if err != nil {
			return domain.Database(err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return domain.Database(err)
		}
		if changed != 1 {
			return domain.Conflict()
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Caller-owned transactions must commit before background work can observe the reset.
	if gdb.TXFromCtx(ctx, dao.Model.DB().GetGroup()) == nil {
		s.enqueueParse(ctx, id)
	}
	return nil
}
