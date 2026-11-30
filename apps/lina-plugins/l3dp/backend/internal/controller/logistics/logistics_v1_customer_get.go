// This file implements the CustomerGet route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
	ordering "lina-plugin-l3dp/backend/internal/service/ordering"
)

// CustomerGet preserves typed responses and route-owned data scope.
func (c *ControllerV1) CustomerGet(ctx context.Context, req *v1.CustomerGetReq) (*v1.CustomerGetRes, error) {
	out, err := c.service.Get(ctx, req.ID, ordering.Customer)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerGetRes{Detail: out}, nil
}
