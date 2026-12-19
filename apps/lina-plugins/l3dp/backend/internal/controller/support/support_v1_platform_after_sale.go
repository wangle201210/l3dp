// This file delegates typed ticket decisions to the scoped support service.

package support

import (
	"context"
	"lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformAfterSale never accepts a customer identity, amount or payment number.
func (c *ControllerV1) PlatformAfterSale(ctx context.Context, req *v1.PlatformAfterSaleReq) (*v1.PlatformAfterSaleRes, error) {
	if err := c.service.Decide(ctx, req.ID, req.Decision); err != nil {
		return nil, err
	}
	return &v1.PlatformAfterSaleRes{}, nil
}
