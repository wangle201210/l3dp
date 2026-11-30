// This file delegates CustomerTicketDetail to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// CustomerTicketDetail returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerTicketDetail(ctx context.Context, req *v1.CustomerTicketDetailReq) (*v1.CustomerTicketDetailRes, error) {
	out, err := c.service.CustomerTicket(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerTicketDetailRes{Detail: out}, nil
}
