// This file delegates ShopUpdate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// ShopUpdate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) ShopUpdate(ctx context.Context, req *v1.ShopUpdateReq) (*v1.ShopUpdateRes, error) {
	if err := bindShopTerms(ctx, &req.ShopInput, false); err != nil {
		return nil, err
	}
	if _, err := c.service.SaveShop(ctx, req.ID, req.ShopInput); err != nil {
		return nil, err
	}
	return &v1.ShopUpdateRes{}, nil
}
