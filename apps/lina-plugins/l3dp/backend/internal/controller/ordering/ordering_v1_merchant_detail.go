// This file implements the MerchantDetail route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// MerchantDetail preserves typed responses and route-owned data scope.
func (c *ControllerV1) MerchantDetail(ctx context.Context, req *v1.MerchantDetailReq) (*v1.MerchantDetailRes, error) {
	out, err := c.service.Get(ctx, req.ID, service.Merchant)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantDetailRes{Detail: out}, nil
}
