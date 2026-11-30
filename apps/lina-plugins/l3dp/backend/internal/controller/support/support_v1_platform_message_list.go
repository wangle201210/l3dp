// This file delegates PlatformMessageList to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformMessageList returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformMessageList(ctx context.Context, req *v1.PlatformMessageListReq) (*v1.PlatformMessageListRes, error) {
	out, err := c.service.PlatformMessages(ctx, req.ID, req.BeforeID, req.Limit)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformMessageListRes{MessagePage: out}, nil
}
