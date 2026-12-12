// This file delegates List to the model domain with typed request boundaries.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// List preserves authenticated ownership and returns a stable API projection.
func (c *ControllerV1) List(ctx context.Context, req *v1.ListReq) (*v1.ListRes, error) {
	out, err := c.service.List(ctx, req.Page, req.PageSize, req.IDs...)
	if err != nil {
		return nil, err
	}
	return &v1.ListRes{Page: out}, nil
}
