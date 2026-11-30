// This file delegates explicit current-user registration to the shared catalog owner.

package catalog

import (
	"context"
	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// RegistrationCreate keeps registration state separate from host authentication and nickname maintenance.
func (c *ControllerV1) RegistrationCreate(ctx context.Context, _ *v1.RegistrationCreateReq) (*v1.RegistrationCreateRes, error) {
	out, err := c.service.RegisterCustomer(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.RegistrationCreateRes{Registration: out}, nil
}
