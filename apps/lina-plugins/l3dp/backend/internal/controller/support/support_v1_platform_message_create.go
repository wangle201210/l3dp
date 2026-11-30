// This file delegates PlatformMessageCreate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformMessageCreate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformMessageCreate(ctx context.Context, req *v1.PlatformMessageCreateReq) (*v1.PlatformMessageCreateRes, error) {
	id, err := c.service.PlatformSend(ctx, req.ID, req.MessageInput)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformMessageCreateRes{ID: id}, nil
}
