// This file delegates AddressCreate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// AddressCreate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) AddressCreate(ctx context.Context, req *v1.AddressCreateReq) (*v1.AddressCreateRes, error) {
	id, err := c.service.SaveAddress(ctx, 0, req.AddressInput)
	if err != nil {
		return nil, err
	}
	return &v1.AddressCreateRes{ID: id}, nil
}
