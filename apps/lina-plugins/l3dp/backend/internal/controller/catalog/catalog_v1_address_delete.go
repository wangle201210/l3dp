// This file delegates AddressDelete to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// AddressDelete returns a validated API projection without exposing persistence models.
func (c *ControllerV1) AddressDelete(ctx context.Context, req *v1.AddressDeleteReq) (*v1.AddressDeleteRes, error) {
	if err := c.service.DeleteAddress(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.AddressDeleteRes{}, nil
}
