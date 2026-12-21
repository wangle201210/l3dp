// This file returns only the currently saved contact image through a fixed authorized endpoint.

package accountmanager

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// CustomerAvatar keeps errors structured and writes safe bitmap data only after business authorization.
func (c *ControllerV1) CustomerAvatar(ctx context.Context, _ *v1.CustomerAvatarReq) (*v1.CustomerAvatarRes, error) {
	out, err := c.service.PublishedImage(ctx, service.Avatar, false)
	if err != nil {
		return nil, err
	}
	return nil, writeImage(ctx, out)
}
