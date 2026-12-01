// This file serves the permission-protected editable policy snapshot.

package pricing

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/pricing/v1"
)

// Get returns the current version, including disabled optional services for administration.
func (c *ControllerV1) Get(ctx context.Context, req *v1.GetReq) (*v1.GetRes, error) {
	out, err := c.service.Get(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GetRes{Policy: out}, nil
}
