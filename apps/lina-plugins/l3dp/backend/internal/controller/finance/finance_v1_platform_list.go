// This file delegates PlatformList to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// PlatformList applies route-owned authorization and stable response projection.
func (c *ControllerV1) PlatformList(ctx context.Context, req *v1.PlatformListReq) (*v1.PlatformListRes, error) {
	out, err := c.service.List(ctx, req.Page, req.PageSize, false)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformListRes{Page: out}, nil
}
