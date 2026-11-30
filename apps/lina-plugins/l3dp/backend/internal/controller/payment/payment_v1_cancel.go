// This file implements the Cancel route through the shared business service.

package payment

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/payment/v1"
	ordering "lina-plugin-l3dp/backend/internal/service/ordering"
)

// Cancel preserves typed responses and route-owned data scope.
func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	if err := c.service.Close(ctx, req.ID); err != nil {
		return nil, err
	}
	if err := c.orders.CancelUnpaid(ctx, req.ID, ordering.Customer); err != nil {
		return nil, err
	}
	return &v1.CancelRes{}, nil
}
