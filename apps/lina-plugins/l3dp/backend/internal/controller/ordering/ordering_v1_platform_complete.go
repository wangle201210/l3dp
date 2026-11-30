// This file implements the PlatformComplete route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformComplete preserves typed responses and route-owned data scope.
func (c *ControllerV1) PlatformComplete(ctx context.Context, req *v1.PlatformCompleteReq) (*v1.PlatformCompleteRes, error) {
	if err := c.service.Complete(ctx, req.ID, req.Version, service.Platform); err != nil {
		return nil, err
	}
	return &v1.PlatformCompleteRes{}, nil
}
