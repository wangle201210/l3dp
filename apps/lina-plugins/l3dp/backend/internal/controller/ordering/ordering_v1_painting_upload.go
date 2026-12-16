// This file opens one bounded multipart image only after route-level authentication and customer authorization.

package ordering

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// PaintingUpload rejects missing or multiple image parts and never accepts an uploader or publication path from the request.
func (c *ControllerV1) PaintingUpload(ctx context.Context, _ *v1.PaintingUploadReq) (*v1.PaintingUploadRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	parts := r.GetUploadFiles("file")
	if len(parts) != 1 || parts[0] == nil {
		return nil, domain.Invalid()
	}
	file := parts[0]
	body, err := file.Open()
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	defer func() {
		if err := body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close painting upload failed: %v", err)
		}
	}()
	id, err := c.pictures.Upload(ctx, file.Filename, body, file.Size)
	if err != nil {
		return nil, err
	}
	return &v1.PaintingUploadRes{FileID: id}, nil
}
