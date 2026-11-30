// This file implements the Review route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// Review preserves typed responses and route-owned data scope.
func (c *ControllerV1) Review(ctx context.Context, req *v1.ReviewReq) (*v1.ReviewRes, error) {
	if err := c.service.Review(ctx, req.ID, req.Version, req.Approved, req.Note); err != nil {
		return nil, err
	}
	return &v1.ReviewRes{}, nil
}
