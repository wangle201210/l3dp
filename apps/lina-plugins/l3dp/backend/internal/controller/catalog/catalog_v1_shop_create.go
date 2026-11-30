// This file delegates ShopCreate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// ShopCreate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) ShopCreate(ctx context.Context, req *v1.ShopCreateReq) (*v1.ShopCreateRes, error) {
	id, err := c.service.SaveShop(ctx, 0, req.ShopInput)
	if err != nil {
		return nil, err
	}
	return &v1.ShopCreateRes{ID: id}, nil
}
