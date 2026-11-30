// This file delegates MarkPaid to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// MarkPaid applies route-owned authorization and stable response projection.
func (c *ControllerV1) MarkPaid(ctx context.Context, req *v1.MarkPaidReq) (*v1.MarkPaidRes, error) {
	if err := c.service.MarkPaid(ctx, req.ID, req.Version, req.PaymentReference); err != nil {
		return nil, err
	}
	return &v1.MarkPaidRes{}, nil
}
