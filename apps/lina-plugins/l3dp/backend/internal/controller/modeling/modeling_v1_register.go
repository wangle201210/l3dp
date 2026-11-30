// This file delegates Register to the model domain with typed request boundaries.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// Register preserves authenticated ownership and returns a stable API projection.
func (c *ControllerV1) Register(ctx context.Context, req *v1.RegisterReq) (*v1.RegisterRes, error) {
	out, err := c.service.Register(ctx, req.FileID)
	if err != nil {
		return nil, err
	}
	return &v1.RegisterRes{Model: out}, nil
}
