// This file forwards the Get endpoint to the business owner without accepting account or storage identities.

package accountmanager

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
)

// Get preserves the typed public contract and route-owned access boundary.
func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (*v1.GetRes, error) {
	out, err := c.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetRes{Manager: out}, nil
}
