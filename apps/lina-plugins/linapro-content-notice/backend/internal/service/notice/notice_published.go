// This file provides authenticated published-content reads with exact tenant and soft-delete isolation.

package notice

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-plugin-linapro-content-notice/backend/internal/dao"
	"lina-plugin-linapro-content-notice/backend/internal/model/do"
)

// publishedModel scopes content before any read or count; administrative bypass
// intentionally cannot merge other tenants into a consumer-facing content feed.
func (s *serviceImpl) publishedModel(ctx context.Context) (*gdb.Model, error) {
	if s == nil || s.bizCtxSvc == nil || s.pluginTableFilter() == nil {
		return nil, bizerr.NewCode(CodeNoticeReadUnauthorized)
	}
	current := s.bizCtxSvc.Current(ctx)
	scope := s.pluginTableFilter().Context(ctx)
	if current.UserID <= 0 || scope.UserID != current.UserID || scope.TenantID < 0 {
		return nil, bizerr.NewCode(CodeNoticeReadUnauthorized)
	}
	return dao.Notice.Ctx(ctx).
		Where(do.Notice{TenantId: scope.TenantID, Status: noticeStatusPublished}), nil
}

// ListPublished reads the current page in one query after one tenant-scoped count.
func (s *serviceImpl) ListPublished(ctx context.Context, in PublishedListInput) (*PublishedListOutput, error) {
	model, err := s.publishedModel(ctx)
	if err != nil {
		return nil, err
	}
	total, err := model.Count()
	if err != nil {
		return nil, bizerr.WrapCode(err, CodeNoticePublishedReadFailed)
	}
	items := make([]*PublishedNotice, 0)
	columns := dao.Notice.Columns()
	if err := model.Fields(columns.Id, columns.Title, columns.Type, columns.Content, columns.FileIds, columns.UpdatedAt).
		Page(max(in.PageNum, 1), min(max(in.PageSize, 1), 100)).
		OrderDesc(dao.Notice.Columns().Id).Scan(&items); err != nil {
		return nil, bizerr.WrapCode(err, CodeNoticePublishedReadFailed)
	}
	return &PublishedListOutput{List: items, Total: total}, nil
}

// GetPublished filters state and tenant in SQL, so inaccessible rows share the same absence result.
func (s *serviceImpl) GetPublished(ctx context.Context, id int64) (*PublishedNotice, error) {
	model, err := s.publishedModel(ctx)
	if err != nil {
		return nil, err
	}
	var item *PublishedNotice
	columns := dao.Notice.Columns()
	if err := model.Fields(columns.Id, columns.Title, columns.Type, columns.Content, columns.FileIds, columns.UpdatedAt).
		Where(do.Notice{Id: id}).Scan(&item); err != nil {
		return nil, bizerr.WrapCode(err, CodeNoticePublishedReadFailed)
	}
	if item == nil {
		return nil, bizerr.NewCode(CodeNoticeNotFound)
	}
	return item, nil
}
