// This file returns the current merchant's code as binary content through a typed, permission-declared route.

package catalog

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/api/catalog/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"strconv"
)

// QRCodeGet keeps missing or unauthorized codes in the standard error envelope and successful images outside it.
func (c *ControllerV1) QRCodeGet(ctx context.Context, _ *v1.QRCodeGetReq) (*v1.QRCodeGetRes, error) {
	image, err := c.codes.Mine(ctx)
	if err != nil {
		return nil, err
	}
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", image.ContentType)
	r.Response.Header().Set("Content-Length", strconv.Itoa(len(image.Bytes)))
	r.Response.Header().Set("Content-Disposition", "inline; filename=shop-code.png")
	r.Response.Header().Set("Cache-Control", "private, no-store")
	if _, err := r.Response.RawWriter().Write(image.Bytes); err != nil {
		logger.Warningf(ctx, "l3dp shop code response failed: %v", err)
	}
	r.ExitAll()
	return nil, nil
}
