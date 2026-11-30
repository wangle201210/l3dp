// This file serves the tenant-scoped published feed without management metadata or per-row lookups.

package notice

import (
	"context"

	"lina-core/pkg/apitime"
	"lina-plugin-linapro-content-notice/backend/api/notice/v1"
	noticesvc "lina-plugin-linapro-content-notice/backend/internal/service/notice"
)

// PublishedList projects only published content allowed by the service's exact tenant boundary.
func (c *ControllerV1) PublishedList(ctx context.Context, req *v1.PublishedListReq) (res *v1.PublishedListRes, err error) {
	out, err := c.noticeSvc.ListPublished(ctx, noticesvc.PublishedListInput{PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	items := make([]*v1.PublishedNoticeItem, 0, len(out.List))
	for _, item := range out.List {
		projection := toAPIPublishedNotice(item)
		items = append(items, &projection)
	}
	return &v1.PublishedListRes{List: items, Total: out.Total}, nil
}

// toAPIPublishedNotice maps the content-only service contract to numeric API timestamps.
func toAPIPublishedNotice(item *noticesvc.PublishedNotice) v1.PublishedNoticeItem {
	return v1.PublishedNoticeItem{Id: item.Id, Title: item.Title, Type: item.Type, Content: item.Content, FileIds: item.FileIds, UpdatedAt: apitime.Milli(item.UpdatedAt)}
}
