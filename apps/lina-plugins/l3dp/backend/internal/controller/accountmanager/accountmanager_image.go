// This file keeps successful raster bytes outside JSON envelopes and prevents persistent caching or content sniffing.

package accountmanager

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
	"strconv"
)

// writeImage publishes only the service's verified PNG/JPEG/WebP result under a fixed inline response.
func writeImage(ctx context.Context, image service.Image) error {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", image.ContentType)
	r.Response.Header().Set("Content-Length", strconv.Itoa(len(image.Bytes)))
	r.Response.Header().Set("Content-Disposition", "inline; filename=account-manager-image")
	r.Response.Header().Set("Cache-Control", "private, no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	r.Response.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	r.Response.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if _, err := r.Response.RawWriter().Write(image.Bytes); err != nil {
		logger.Warningf(ctx, "l3dp manager image response failed: %v", err)
	}
	r.ExitAll()
	return nil
}
