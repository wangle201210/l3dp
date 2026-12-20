// This file exposes a bounded platform-only summary without customer or message content.

package support

import (
	"context"
	"lina-plugin-l3dp/backend/api/support/v1"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformTicketUnread checks only the current account's support scope.
func (c *ControllerV1) PlatformTicketUnread(ctx context.Context, req *v1.PlatformTicketUnreadReq) (*v1.PlatformTicketUnreadRes, error) {
	out, err := c.service.UnreadTicket(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status, Kind: req.Kind, OrderNo: req.OrderNo})
	if err != nil {
		return nil, err
	}
	return &v1.PlatformTicketUnreadRes{AttentionSummary: out}, nil
}
