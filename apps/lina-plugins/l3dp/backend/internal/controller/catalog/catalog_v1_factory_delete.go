// This file delegates FactoryDelete to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// FactoryDelete returns a validated API projection without exposing persistence models.
func (c *ControllerV1) FactoryDelete(ctx context.Context, req *v1.FactoryDeleteReq) (*v1.FactoryDeleteRes, error) {
	if err := c.service.DeleteFactory(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.FactoryDeleteRes{}, nil
}
