// This file delegates Get to the authorized staff alert configuration owner.

package staffalert

import (
	"context"
	"lina-plugin-l3dp/backend/api/staffalert/v1"
)

// Get preserves the service's platform-only boundary and sanitized error contract.
func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (*v1.GetRes, error) {
	out, err := c.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetRes{Config: out}, nil
}
