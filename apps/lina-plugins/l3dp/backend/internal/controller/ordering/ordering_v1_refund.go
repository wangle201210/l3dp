// This file implements the Refund route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// Refund preserves typed responses and route-owned data scope.
func (c *ControllerV1) Refund(ctx context.Context, req *v1.RefundReq) (*v1.RefundRes, error) {
	if err := c.service.RequestRefund(ctx, req.ID, req.Note); err != nil {
		return nil, err
	}
	return &v1.RefundRes{}, nil
}
