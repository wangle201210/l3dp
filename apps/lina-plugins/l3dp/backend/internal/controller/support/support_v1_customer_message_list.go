// This file delegates CustomerMessageList to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// CustomerMessageList returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerMessageList(ctx context.Context, req *v1.CustomerMessageListReq) (*v1.CustomerMessageListRes, error) {
	out, err := c.service.CustomerMessages(ctx, req.ID, req.BeforeID, req.Limit)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerMessageListRes{MessagePage: out}, nil
}
