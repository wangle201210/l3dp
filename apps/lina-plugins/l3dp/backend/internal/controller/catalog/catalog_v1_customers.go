// This file delegates Customers to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// Customers returns a validated API projection without exposing persistence models.
func (c *ControllerV1) Customers(ctx context.Context, req *v1.CustomersReq) (*v1.CustomersRes, error) {
	out, err := c.service.Customers(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword})
	if err != nil {
		return nil, err
	}
	return &v1.CustomersRes{Page: out}, nil
}
