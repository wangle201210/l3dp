// This file delegates Get to the model domain with typed request boundaries.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// Get preserves authenticated ownership and returns a stable API projection.
func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (*v1.GetRes, error) {
	out, err := c.service.Get(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.GetRes{Model: out}, nil
}
