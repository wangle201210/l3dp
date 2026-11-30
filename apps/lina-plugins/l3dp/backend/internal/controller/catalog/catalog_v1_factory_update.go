// This file delegates FactoryUpdate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// FactoryUpdate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) FactoryUpdate(ctx context.Context, req *v1.FactoryUpdateReq) (*v1.FactoryUpdateRes, error) {
	if _, err := c.service.SaveFactory(ctx, req.ID, req.FactoryInput); err != nil {
		return nil, err
	}
	return &v1.FactoryUpdateRes{}, nil
}
