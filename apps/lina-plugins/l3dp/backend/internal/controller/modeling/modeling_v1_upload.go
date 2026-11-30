// This file streams one registered customer's multipart model to the official file-center adapter.

package modeling

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/api/modeling/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Upload accepts one actual multipart file and never accepts uploader, object path or claimed geometry from the caller.
func (c *ControllerV1) Upload(ctx context.Context, _ *v1.UploadReq) (*v1.UploadRes, error) {
	request := g.RequestFromCtx(ctx)
	if request == nil {
		return nil, domain.Invalid()
	}
	parts := request.GetUploadFiles("file")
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
			logger.Warningf(ctx, "l3dp close uploaded model failed: %v", err)
		}
	}()
	out, err := c.service.Upload(ctx, file.Filename, body, file.Size)
	if err != nil {
		return nil, err
	}
	return &v1.UploadRes{UploadedFile: out}, nil
}
