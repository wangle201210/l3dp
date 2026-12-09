// This file delegates MerchantUnread to route-owned scope and the shared order read-state owner.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// MerchantUnread never trusts a caller-provided account or merchant identity.
func (c *ControllerV1) MerchantUnread(ctx context.Context, req *v1.MerchantUnreadReq) (*v1.MerchantUnreadRes, error) {
	out, err := c.service.Unread(ctx, service.Merchant)
	if err != nil {
		return nil, err
	}
	return &v1.MerchantUnreadRes{HasUnread: out}, nil
}
