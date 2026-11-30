// This file delegates CustomerMessageCreate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// CustomerMessageCreate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerMessageCreate(ctx context.Context, req *v1.CustomerMessageCreateReq) (*v1.CustomerMessageCreateRes, error) {
	id, err := c.service.CustomerSend(ctx, req.ID, req.MessageInput)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerMessageCreateRes{ID: id}, nil
}
