// This file delegates ShopDelete to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// ShopDelete returns a validated API projection without exposing persistence models.
func (c *ControllerV1) ShopDelete(ctx context.Context, req *v1.ShopDeleteReq) (*v1.ShopDeleteRes, error) {
	if err := c.service.DeleteShop(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.ShopDeleteRes{}, nil
}
