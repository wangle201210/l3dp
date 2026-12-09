// This file delegates PlatformUnread to route-owned scope and the shared order read-state owner.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformUnread never trusts a caller-provided account or merchant identity.
func (c *ControllerV1) PlatformUnread(ctx context.Context, req *v1.PlatformUnreadReq) (*v1.PlatformUnreadRes, error) {
	out, err := c.service.Unread(ctx, service.Platform)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformUnreadRes{HasUnread: out}, nil
}
