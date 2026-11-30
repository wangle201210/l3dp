// This file delegates MaterialCreate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// MaterialCreate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MaterialCreate(ctx context.Context, req *v1.MaterialCreateReq) (*v1.MaterialCreateRes, error) {
	id, err := c.service.SaveMaterial(ctx, 0, req.MaterialInput)
	if err != nil {
		return nil, err
	}
	return &v1.MaterialCreateRes{ID: id}, nil
}
