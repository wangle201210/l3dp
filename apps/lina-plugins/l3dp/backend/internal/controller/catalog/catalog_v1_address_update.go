// This file delegates AddressUpdate to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// AddressUpdate returns a validated API projection without exposing persistence models.
func (c *ControllerV1) AddressUpdate(ctx context.Context, req *v1.AddressUpdateReq) (*v1.AddressUpdateRes, error) {
	if _, err := c.service.SaveAddress(ctx, req.ID, req.AddressInput); err != nil {
		return nil, err
	}
	return &v1.AddressUpdateRes{}, nil
}
