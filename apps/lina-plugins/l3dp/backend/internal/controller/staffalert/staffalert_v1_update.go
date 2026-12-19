// This file delegates Update to the authorized staff alert configuration owner.

package staffalert

import (
	"context"
	"lina-plugin-l3dp/backend/api/staffalert/v1"
)

// Update preserves the service's platform-only boundary and sanitized error contract.
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	out, err := c.service.Update(ctx, req.Config)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Config: out}, nil
}
