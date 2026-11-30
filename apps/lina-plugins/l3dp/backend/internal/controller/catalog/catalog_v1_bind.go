// This file delegates Bind to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// Bind returns a validated API projection without exposing persistence models.
func (c *ControllerV1) Bind(ctx context.Context, req *v1.BindReq) (*v1.BindRes, error) {
	out, err := c.service.BindShop(ctx, req.ShopCode)
	if err != nil {
		return nil, err
	}
	return &v1.BindRes{PublicCustomer: out}, nil
}
