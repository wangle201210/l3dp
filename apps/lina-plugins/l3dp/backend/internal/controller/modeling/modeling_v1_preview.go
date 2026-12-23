// This file delegates authorized customer model preview reads to the shared model service.

package modeling

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Preview streams only a verified ready model representation after scope and resource checks.
func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	file, err := c.service.OpenPreview(ctx, req.ID, false, r.Header.Values("If-None-Match")...)
	if err != nil {
		return nil, err
	}
	if err := writePreview(ctx, file); err != nil {
		return nil, err
	}
	return nil, nil
}
