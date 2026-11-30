// This file delegates PlatformTicketUpdate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformTicketUpdate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformTicketUpdate(ctx context.Context, req *v1.PlatformTicketUpdateReq) (*v1.PlatformTicketUpdateRes, error) {
	if err := c.service.Update(ctx, req.ID, req.UpdateInput); err != nil {
		return nil, err
	}
	return &v1.PlatformTicketUpdateRes{}, nil
}
