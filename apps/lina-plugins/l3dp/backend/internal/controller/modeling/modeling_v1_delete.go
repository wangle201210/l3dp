// This file delegates customer model removal with a required optimistic version.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Delete only accepts an explicit version, including zero for newly registered models.
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	if req.Version == nil {
		return nil, domain.Invalid()
	}
	if err := c.service.Delete(ctx, req.ID, *req.Version); err != nil {
		return nil, err
	}
	return &v1.DeleteRes{}, nil
}
