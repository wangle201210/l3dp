// This file delegates MerchantRead to route-owned scope and the shared order read-state owner.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// MerchantRead never trusts a caller-provided account or merchant identity.
func (c *ControllerV1) MerchantRead(ctx context.Context, req *v1.MerchantReadReq) (*v1.MerchantReadRes, error) {
	if err := c.service.MarkRead(ctx, req.ID, req.ActivityVersion, service.Merchant); err != nil {
		return nil, err
	}
	return &v1.MerchantReadRes{}, nil
}
