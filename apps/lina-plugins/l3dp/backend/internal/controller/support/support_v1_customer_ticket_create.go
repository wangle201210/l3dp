// This file delegates CustomerTicketCreate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// CustomerTicketCreate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerTicketCreate(ctx context.Context, req *v1.CustomerTicketCreateReq) (*v1.CustomerTicketCreateRes, error) {
	id, err := c.service.Create(ctx, req.CreateInput)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerTicketCreateRes{ID: id}, nil
}
