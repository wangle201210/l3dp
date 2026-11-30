// This file implements the Create route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
)

// Create preserves typed responses and route-owned data scope.
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	out, err := c.service.Create(ctx, req.ID, req.Request)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Shipment: out}, nil
}
