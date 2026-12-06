// This file delegates PlatformTicketList to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformTicketList returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformTicketList(ctx context.Context, req *v1.PlatformTicketListReq) (*v1.PlatformTicketListRes, error) {
	out, err := c.service.PlatformTickets(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, Kind: req.Kind, OrderNo: req.OrderNo, CustomerID: req.CustomerID, AssignedTo: req.AssignedTo})
	if err != nil {
		return nil, err
	}
	return &v1.PlatformTicketListRes{Page: out}, nil
}
