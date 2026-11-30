// This file serves one published notice while preserving identical not-found responses for hidden content.

package notice

import (
	"context"

	"lina-plugin-linapro-content-notice/backend/api/notice/v1"
)

// PublishedGet returns the content-only projection after tenant and publication checks in SQL.
func (c *ControllerV1) PublishedGet(ctx context.Context, req *v1.PublishedGetReq) (res *v1.PublishedGetRes, err error) {
	out, err := c.noticeSvc.GetPublished(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.PublishedGetRes{PublishedNoticeItem: toAPIPublishedNotice(out)}, nil
}
