// This file delegates PlatformDetail to the settlement owner.

package finance

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/finance/v1"
)

// PlatformDetail applies route-owned authorization and stable response projection.
func (c *ControllerV1) PlatformDetail(ctx context.Context, req *v1.PlatformDetailReq) (*v1.PlatformDetailRes, error) {
	out, err := c.service.Detail(ctx, req.ID, req.Page, req.PageSize, false)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformDetailRes{Detail: out}, nil
}
