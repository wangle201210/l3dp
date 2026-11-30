// This file delegates explicit current-user registration to the shared catalog owner.

package catalog

import (
	"context"
	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// RegistrationGet keeps registration state separate from host authentication and nickname maintenance.
func (c *ControllerV1) RegistrationGet(ctx context.Context, _ *v1.RegistrationGetReq) (*v1.RegistrationGetRes, error) {
	out, err := c.service.Registration(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.RegistrationGetRes{Registration: out}, nil
}
