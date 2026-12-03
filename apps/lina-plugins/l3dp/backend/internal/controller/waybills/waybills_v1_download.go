// This file streams one authorized private PDF as an attachment without exposing its storage path.

package waybills

import (
	"context"
	"io"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/domain"

	"lina-plugin-l3dp/backend/api/waybills/v1"
)

// Download obtains a fully read private document only after order authorization.
func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	file, err := c.service.Open(ctx, req.ID, req.FileID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := file.Body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close waybill attachment failed: %v", err)
		}
	}()
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", "application/pdf")
	r.Response.Header().Set("Content-Length", strconv.FormatInt(file.SizeBytes, 10))
	r.Response.Header().Set("Content-Disposition", "attachment; filename="+file.Filename)
	r.Response.Header().Set("Cache-Control", "private, no-store")
	r.Response.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(r.Response.RawWriter(), file.Body); err != nil {
		logger.Warningf(ctx, "l3dp waybill attachment download failed: %v", err)
	}
	r.ExitAll()
	return nil, nil
}
