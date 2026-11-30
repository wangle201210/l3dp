// This file delegates MerchantDetail to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// MerchantDetail applies route-owned authorization and stable response projection.
func (c *ControllerV1) MerchantDetail(ctx context.Context, req *v1.MerchantDetailReq) (*v1.MerchantDetailRes, error) {
	out, err := c.service.Detail(ctx, req.ID, req.Page, req.PageSize, true)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantDetailRes{Detail: out}, nil
}
