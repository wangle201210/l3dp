// This file delegates the platform customer model page to the shared authorized model service.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// PlatformList returns bounded, path-free model recovery information for an authorized platform actor.
func (c *ControllerV1) PlatformList(ctx context.Context, req *v1.PlatformListReq) (*v1.PlatformListRes, error) {
	page, err := c.service.ListForCustomer(ctx, req.ID, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformListRes{PlatformPage: page}, nil
}
