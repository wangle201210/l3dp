// This file delegates Addresses to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// Addresses returns a validated API projection without exposing persistence models.
func (c *ControllerV1) Addresses(ctx context.Context, req *v1.AddressesReq) (*v1.AddressesRes, error) {
	out, err := c.service.Addresses(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.AddressesRes{Items: out}, nil
}
