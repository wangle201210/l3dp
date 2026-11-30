// This file implements the Login route through the shared business service.

package wxauth

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/wxauth/v1"
)

// Login preserves typed responses and route-owned data scope.
func (c *ControllerV1) Login(ctx context.Context, req *v1.LoginReq) (*v1.LoginRes, error) {
	out, err := c.service.Login(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return &v1.LoginRes{Session: out}, nil
}
