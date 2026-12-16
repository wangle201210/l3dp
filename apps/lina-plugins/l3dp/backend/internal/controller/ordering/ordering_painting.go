// This file keeps successful raster bytes outside JSON envelopes and prevents persistent caching or content sniffing.

package ordering

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/painting"
	"strconv"
)

// writePaintingImage publishes only the service's verified PNG/JPEG result under a fixed inline response.
func writePaintingImage(ctx context.Context, image service.Image) error {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", image.Mime)
	r.Response.Header().Set("Content-Length", strconv.Itoa(len(image.Data)))
	r.Response.Header().Set("Content-Disposition", "inline; filename=painting-reference")
	r.Response.Header().Set("Cache-Control", "private, no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	r.Response.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	r.Response.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if _, err := r.Response.RawWriter().Write(image.Data); err != nil {
		logger.Warningf(ctx, "l3dp painting image response failed: %v", err)
	}
	r.ExitAll()
	return nil
}
