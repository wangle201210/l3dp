// This file streams an authorized immutable model with typed permission metadata so host data scope is loaded before business checks.

package ordering

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"io"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"strconv"
)

// ReviewModel validates order/item membership through its owner, then reads only the server-selected archive.
func (c *ControllerV1) ReviewModel(ctx context.Context, req *v1.ReviewModelReq) (*v1.ReviewModelRes, error) {
	archive, err := c.service.ReviewModel(ctx, req.ID, req.ItemID)
	if err != nil {
		return nil, err
	}
	stream, err := c.storage.Get(ctx, storagecap.GetInput{Path: archive.StoragePath})
	if err != nil {
		return nil, err
	}
	if stream == nil || !stream.Found || stream.Body == nil {
		return nil, domain.NotFound()
	}
	defer func() {
		if err := stream.Body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close model stream failed: %v", err)
		}
	}()
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", "application/octet-stream")
	r.Response.Header().Set("Content-Length", strconv.FormatInt(archive.SizeBytes, 10))
	r.Response.Header().Set("Content-Disposition", "attachment; filename="+archive.Filename)
	r.Response.Header().Set("Cache-Control", "private, no-store")
	if _, err := io.Copy(r.Response.RawWriter(), stream.Body); err != nil {
		logger.Warningf(ctx, "l3dp model review download failed: %v", err)
	}
	r.ExitAll()
	return nil, nil
}
