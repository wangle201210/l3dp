// This file implements the Retry route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
)

// Retry preserves typed responses and route-owned data scope.
func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	out, err := c.service.Retry(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.RetryRes{Shipment: out}, nil
}
