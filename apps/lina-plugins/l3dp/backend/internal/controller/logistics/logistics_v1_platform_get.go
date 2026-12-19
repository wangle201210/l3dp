// This file implements the PlatformGet route through the shared business service.

package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
	ordering "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformGet preserves typed responses and route-owned data scope.
func (c *ControllerV1) PlatformGet(ctx context.Context, req *v1.PlatformGetReq) (*v1.PlatformGetRes, error) {
	out, err := c.service.GetForTicket(ctx, req.ID, req.TicketID, ordering.Platform)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformGetRes{Detail: out}, nil
}
