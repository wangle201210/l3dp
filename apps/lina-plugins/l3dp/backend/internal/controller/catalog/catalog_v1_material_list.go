// This file delegates MaterialList to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// MaterialList returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MaterialList(ctx context.Context, req *v1.MaterialListReq) (*v1.MaterialListRes, error) {
	out, err := c.service.Materials(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status}, true)
	if err != nil {
		return nil, err
	}
	return &v1.MaterialListRes{Page: out}, nil
}
