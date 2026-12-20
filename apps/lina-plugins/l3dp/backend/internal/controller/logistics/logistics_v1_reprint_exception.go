// This file forwards the audited reprint decision without granting access to original parcels.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
)

// ReprintException commits a local decision only. A replacement booking requires a separate user action.
func (c *ControllerV1) ReprintException(ctx context.Context, req *v1.ReprintExceptionReq) (*v1.ReprintExceptionRes, error) {
	if err := c.service.ReprintException(ctx, req.ID, req.ExceptionInput); err != nil {
		return nil, err
	}
	return &v1.ReprintExceptionRes{}, nil
}
