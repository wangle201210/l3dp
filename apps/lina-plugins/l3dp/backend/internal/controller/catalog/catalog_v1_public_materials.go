// This file delegates PublicMaterials to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
)

// PublicMaterials returns a validated API projection without exposing persistence models.
func (c *ControllerV1) PublicMaterials(ctx context.Context, req *v1.PublicMaterialsReq) (*v1.PublicMaterialsRes, error) {
	out, err := c.service.Materials(ctx, service.Query{Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword}, false)
	if err != nil {
		return nil, err
	}
	return &v1.PublicMaterialsRes{Page: out}, nil
}
