// This file forwards one version-checked replacement policy without accepting owner metadata.

package pricing

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/pricing/v1"
)

// Update persists one atomic policy document and returns its incremented version.
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	out, err := c.service.Update(ctx, req.Policy)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Policy: out}, nil
}
