// This file delegates authorized platform model preview reads to the shared model service.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// PlatformPreview streams only a verified ready model representation after scope and resource checks.
func (c *ControllerV1) PlatformPreview(ctx context.Context, req *v1.PlatformPreviewReq) (*v1.PlatformPreviewRes, error) {
	file, err := c.service.OpenPreview(ctx, req.ID, true)
	if err != nil {
		return nil, err
	}
	if err := writePreview(ctx, file); err != nil {
		return nil, err
	}
	return nil, nil
}
