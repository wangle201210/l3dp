// This file implements the MerchantGet route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
	ordering "lina-plugin-l3dp/backend/internal/service/ordering"
)

// MerchantGet preserves typed responses and route-owned data scope.
func (c *ControllerV1) MerchantGet(ctx context.Context, req *v1.MerchantGetReq) (*v1.MerchantGetRes, error) {
	out, err := c.service.Get(ctx, req.ID, ordering.Merchant)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantGetRes{Detail: out}, nil
}
