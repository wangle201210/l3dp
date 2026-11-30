// This file delegates Members to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// Members returns a validated API projection without exposing persistence models.
func (c *ControllerV1) Members(ctx context.Context, req *v1.MembersReq) (*v1.MembersRes, error) {
	out, err := c.service.Members(ctx, req.ID, service.Query{Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &v1.MembersRes{Page: out}, nil
}
