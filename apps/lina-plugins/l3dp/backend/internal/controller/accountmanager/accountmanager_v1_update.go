// This file forwards the Update endpoint to the business owner without accepting account or storage identities.

package accountmanager

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
)

// Update preserves the typed public contract and route-owned access boundary.
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	out, err := c.service.Update(ctx, req.Manager)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Manager: out}, nil
}
