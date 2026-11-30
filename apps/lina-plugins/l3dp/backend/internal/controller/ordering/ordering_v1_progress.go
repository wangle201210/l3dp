// This file implements the Progress route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// Progress preserves typed responses and route-owned data scope.
func (c *ControllerV1) Progress(ctx context.Context, req *v1.ProgressReq) (*v1.ProgressRes, error) {
	if err := c.service.Progress(ctx, req.ID, req.Version, req.Status); err != nil {
		return nil, err
	}
	return &v1.ProgressRes{}, nil
}
