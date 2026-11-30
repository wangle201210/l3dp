// This file delegates ShopList to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// ShopList returns a validated API projection without exposing persistence models.
func (c *ControllerV1) ShopList(ctx context.Context, req *v1.ShopListReq) (*v1.ShopListRes, error) {
	out, err := c.service.Shops(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	return &v1.ShopListRes{Page: out}, nil
}
