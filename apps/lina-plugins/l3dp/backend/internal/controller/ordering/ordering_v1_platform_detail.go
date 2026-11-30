// This file implements the PlatformDetail route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformDetail preserves typed responses and route-owned data scope.
func (c *ControllerV1) PlatformDetail(ctx context.Context, req *v1.PlatformDetailReq) (*v1.PlatformDetailRes, error) {
	out, err := c.service.Get(ctx, req.ID, service.Platform)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformDetailRes{Detail: out}, nil
}
