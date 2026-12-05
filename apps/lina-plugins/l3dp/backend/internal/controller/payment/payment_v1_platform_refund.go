// This file delegates authorized platform refund inspection to the shared payment owner.
package payment

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/payment/v1"
)

// PlatformRefund reads an existing refund without provider side effects.
func (c *ControllerV1) PlatformRefund(ctx context.Context, req *v1.PlatformRefundReq) (*v1.PlatformRefundRes, error) {
	row, err := c.service.PlatformRefund(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformRefundRes{Refund: row}, nil
}
