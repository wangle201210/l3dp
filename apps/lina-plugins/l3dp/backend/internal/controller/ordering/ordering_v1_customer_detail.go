// This file implements the CustomerDetail route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// CustomerDetail preserves typed responses and route-owned data scope.
func (c *ControllerV1) CustomerDetail(ctx context.Context, req *v1.CustomerDetailReq) (*v1.CustomerDetailRes, error) {
	out, err := c.service.Get(ctx, req.ID, service.Customer)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerDetailRes{Detail: out}, nil
}
