// This file passes the displayed message to the authorized ticket owner.

package support

import (
	"context"
	"lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformTicketRead advances only the authenticated operator's cursor.
func (c *ControllerV1) PlatformTicketRead(ctx context.Context, req *v1.PlatformTicketReadReq) (*v1.PlatformTicketReadRes, error) {
	if err := c.service.MarkTicketRead(ctx, req.ID, req.MessageID); err != nil {
		return nil, err
	}
	return &v1.PlatformTicketReadRes{}, nil
}
