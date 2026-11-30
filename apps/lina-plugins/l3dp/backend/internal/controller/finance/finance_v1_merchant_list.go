// This file delegates MerchantList to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// MerchantList applies route-owned authorization and stable response projection.
func (c *ControllerV1) MerchantList(ctx context.Context, req *v1.MerchantListReq) (*v1.MerchantListRes, error) {
	out, err := c.service.List(ctx, req.Page, req.PageSize, true)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantListRes{Page: out}, nil
}
