// This file delegates authorized customer model preview reads to the shared model service.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// Preview streams only a verified ready model representation after scope and resource checks.
func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	file, err := c.service.OpenPreview(ctx, req.ID, false)
	if err != nil {
		return nil, err
	}
	if err := writePreview(ctx, file); err != nil {
		return nil, err
	}
	return nil, nil
}
