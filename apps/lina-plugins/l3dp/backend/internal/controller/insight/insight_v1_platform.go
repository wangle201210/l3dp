// This file serves the separately authorized platform operating dashboard.

package insight

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/insight/v1"
)

// Platform preserves the service's platform permission and whole-data-scope boundary.
func (c *ControllerV1) Platform(ctx context.Context, req *v1.PlatformReq) (*v1.PlatformRes, error) {
	out, err := c.service.Platform(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformRes{PlatformDashboard: out}, nil
}
