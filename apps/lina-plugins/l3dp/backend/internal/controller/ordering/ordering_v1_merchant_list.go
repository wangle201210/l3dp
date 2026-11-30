// This file implements the MerchantList route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// MerchantList preserves typed responses and route-owned data scope.
func (c *ControllerV1) MerchantList(ctx context.Context, req *v1.MerchantListReq) (*v1.MerchantListRes, error) {
	out, err := c.service.List(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Status: req.Status, Keyword: req.Keyword, ShopID: req.ShopID}, service.Merchant)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantListRes{Page: out}, nil
}
