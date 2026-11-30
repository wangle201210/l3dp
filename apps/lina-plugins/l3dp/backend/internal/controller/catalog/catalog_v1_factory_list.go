// This file delegates FactoryList to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// FactoryList returns a validated API projection without exposing persistence models.
func (c *ControllerV1) FactoryList(ctx context.Context, req *v1.FactoryListReq) (*v1.FactoryListRes, error) {
	out, err := c.service.Factories(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	return &v1.FactoryListRes{Page: out}, nil
}
