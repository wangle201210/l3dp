// This file implements the CustomerComplete route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// CustomerComplete preserves typed responses and route-owned data scope.
func (c *ControllerV1) CustomerComplete(ctx context.Context, req *v1.CustomerCompleteReq) (*v1.CustomerCompleteRes, error) {
	if err := c.service.Complete(ctx, req.ID, req.Version, service.Customer); err != nil {
		return nil, err
	}
	return &v1.CustomerCompleteRes{}, nil
}
