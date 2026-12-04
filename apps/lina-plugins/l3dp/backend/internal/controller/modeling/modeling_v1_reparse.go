// This file delegates explicit platform reparse admission with the operator's last-read version.

package modeling

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/modeling/v1"
)

// Reparse acknowledges a durable reset and leaves execution and version claiming to the shared model service.
func (c *ControllerV1) Reparse(ctx context.Context, req *v1.ReparseReq) (*v1.ReparseRes, error) {
	if err := c.service.Reparse(ctx, req.ID, req.Version); err != nil {
		return nil, err
	}
	return &v1.ReparseRes{}, nil
}
