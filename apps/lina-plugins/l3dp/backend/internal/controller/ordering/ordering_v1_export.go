// This file streams the bounded CSV result using explicit binary metadata after service-level export authorization.

package ordering

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Export writes CSV bytes directly; business errors stay in the host error envelope and no partial download is emitted.
func (c *ControllerV1) Export(ctx context.Context, req *v1.ExportReq) (*v1.ExportRes, error) {
	file, err := c.service.Export(ctx, queryInput(req.OrderFilters, 1, 100))
	if err != nil {
		return nil, err
	}
	request := g.RequestFromCtx(ctx)
	if request == nil {
		return nil, domain.Unavailable(nil)
	}
	request.Response.Header().Set("Content-Type", file.ContentType)
	request.Response.Header().Set("Content-Disposition", `attachment; filename="`+file.Filename+`"`)
	request.Response.Header().Set("Cache-Control", "private, no-store")
	request.Response.Header().Set("X-Content-Type-Options", "nosniff")
	request.Response.WriteOver(file.Bytes)
	request.ExitAll()
	return nil, nil
}
