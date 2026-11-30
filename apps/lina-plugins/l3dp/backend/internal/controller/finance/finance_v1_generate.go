// This file delegates Generate to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// Generate applies route-owned authorization and stable response projection.
func (c *ControllerV1) Generate(ctx context.Context, req *v1.GenerateReq) (*v1.GenerateRes, error) {
	out, err := c.service.Generate(ctx, req.ShopID, req.PeriodStart)
	if err != nil {
		return nil, err
	}
	return &v1.GenerateRes{Statement: out}, nil
}
