// This file serves an operating dashboard scoped only by the current merchant session.

package insight

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/insight/v1"
)

// Shop accepts no caller-controlled merchant identifier.
func (c *ControllerV1) Shop(ctx context.Context, req *v1.ShopReq) (*v1.ShopRes, error) {
	out, err := c.service.Shop(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ShopRes{ShopDashboard: out}, nil
}
