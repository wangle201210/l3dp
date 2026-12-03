// This file returns a bounded, order-authorized page of private SF waybill metadata.

package waybills

import (
	"context"

	"lina-plugin-l3dp/backend/api/waybills/v1"
)

// List preserves the service's order visibility and opaque storage cursor boundary.
func (c *ControllerV1) List(ctx context.Context, req *v1.ListReq) (*v1.ListRes, error) {
	page, err := c.service.List(ctx, req.ID, req.Cursor, req.Limit)
	if err != nil {
		return nil, err
	}
	return &v1.ListRes{Page: page}, nil
}
