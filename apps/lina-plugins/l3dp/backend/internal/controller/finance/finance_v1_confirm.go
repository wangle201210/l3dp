// This file delegates Confirm to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// Confirm applies route-owned authorization and stable response projection.
func (c *ControllerV1) Confirm(ctx context.Context, req *v1.ConfirmReq) (*v1.ConfirmRes, error) {
	if err := c.service.Confirm(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.ConfirmRes{}, nil
}
