// This file delegates MaterialDelete to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// MaterialDelete returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MaterialDelete(ctx context.Context, req *v1.MaterialDeleteReq) (*v1.MaterialDeleteRes, error) {
	if err := c.service.DeleteMaterial(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.MaterialDeleteRes{}, nil
}
