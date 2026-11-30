// This file implements the Get route through the shared business service.

package payment

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/payment/v1"
)

// Get preserves typed responses and route-owned data scope.
func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (*v1.GetRes, error) {
	out, err := c.service.Get(ctx, req.Number)
	if err != nil {
		return nil, err
	}
	return &v1.GetRes{Payment: out}, nil
}
