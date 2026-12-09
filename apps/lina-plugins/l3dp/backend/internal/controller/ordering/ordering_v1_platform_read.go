// This file delegates PlatformRead to route-owned scope and the shared order read-state owner.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformRead never trusts a caller-provided account or merchant identity.
func (c *ControllerV1) PlatformRead(ctx context.Context, req *v1.PlatformReadReq) (*v1.PlatformReadRes, error) {
	if err := c.service.MarkRead(ctx, req.ID, req.ActivityVersion, service.Platform); err != nil {
		return nil, err
	}
	return &v1.PlatformReadRes{}, nil
}
