// This file implements the Place route through the shared business service.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// Place preserves typed responses and route-owned data scope.
func (c *ControllerV1) Place(ctx context.Context, req *v1.PlaceReq) (*v1.PlaceRes, error) {
	out, err := c.service.Place(ctx, req.PlaceInput)
	if err != nil {
		return nil, err
	}
	return &v1.PlaceRes{Order: out}, nil
}
