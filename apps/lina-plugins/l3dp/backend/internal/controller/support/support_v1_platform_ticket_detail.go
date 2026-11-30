// This file delegates PlatformTicketDetail to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformTicketDetail returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformTicketDetail(ctx context.Context, req *v1.PlatformTicketDetailReq) (*v1.PlatformTicketDetailRes, error) {
	out, err := c.service.PlatformTicket(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.PlatformTicketDetailRes{Detail: out}, nil
}
