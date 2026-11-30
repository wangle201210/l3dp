// This file delegates CustomerTicketList to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// CustomerTicketList returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerTicketList(ctx context.Context, req *v1.CustomerTicketListReq) (*v1.CustomerTicketListRes, error) {
	out, err := c.service.CustomerTickets(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, Kind: req.Kind, OrderID: req.OrderID})
	if err != nil {
		return nil, err
	}
	return &v1.CustomerTicketListRes{Page: out}, nil
}
