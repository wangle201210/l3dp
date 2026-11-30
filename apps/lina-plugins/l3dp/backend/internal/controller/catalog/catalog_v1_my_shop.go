// This file delegates MyShop to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// MyShop returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MyShop(ctx context.Context, req *v1.MyShopReq) (*v1.MyShopRes, error) {
	out, err := c.service.MyShop(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.MyShopRes{Shop: out}, nil
}
