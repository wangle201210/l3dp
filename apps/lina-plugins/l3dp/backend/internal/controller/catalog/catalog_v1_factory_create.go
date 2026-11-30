// This file delegates FactoryCreate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// FactoryCreate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) FactoryCreate(ctx context.Context, req *v1.FactoryCreateReq) (*v1.FactoryCreateRes, error) {
	id, err := c.service.SaveFactory(ctx, 0, req.FactoryInput)
	if err != nil {
		return nil, err
	}
	return &v1.FactoryCreateRes{ID: id}, nil
}
