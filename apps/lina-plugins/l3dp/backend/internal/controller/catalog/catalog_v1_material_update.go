// This file delegates MaterialUpdate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// MaterialUpdate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MaterialUpdate(ctx context.Context, req *v1.MaterialUpdateReq) (*v1.MaterialUpdateRes, error) {
	if _, err := c.service.SaveMaterial(ctx, req.ID, req.MaterialInput); err != nil {
		return nil, err
	}
	return &v1.MaterialUpdateRes{}, nil
}
