// This file delegates Templates to the authorized staff alert configuration owner.

package staffalert

import (
	"context"
	"lina-plugin-l3dp/backend/api/staffalert/v1"
)

// Templates preserves the service's platform-only boundary and sanitized error contract.
func (c *ControllerV1) Templates(ctx context.Context, req *v1.TemplatesReq) (*v1.TemplatesRes, error) {
	out, err := c.service.Templates(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.TemplatesRes{Items: out}, nil
}
