// This file implements the Cancel route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
)

// Cancel preserves typed responses and route-owned data scope.
func (c *ControllerV1) Cancel(ctx context.Context, req *v1.CancelReq) (*v1.CancelRes, error) {
	if err := c.service.Cancel(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.CancelRes{}, nil
}
