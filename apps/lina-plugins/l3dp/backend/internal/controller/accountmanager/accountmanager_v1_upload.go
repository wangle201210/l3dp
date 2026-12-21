// This file opens one bounded multipart image only after route-level authentication and dedicated write permission.

package accountmanager

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// Upload rejects missing or multiple image parts and never accepts an uploader or publication path from the request.
func (c *ControllerV1) Upload(ctx context.Context, _ *v1.UploadReq) (*v1.UploadRes, error) {
	id, err := c.uploadImage(ctx, service.QRCode)
	if err != nil {
		return nil, err
	}
	return &v1.UploadRes{FileID: id}, nil
}

// uploadImage accepts exactly one file and uses only the kind assigned by the endpoint.
func (c *ControllerV1) uploadImage(ctx context.Context, kind service.ImageKind) (string, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return "", domain.Invalid()
	}
	parts := r.GetUploadFiles("file")
	if len(parts) != 1 || parts[0] == nil {
		return "", domain.Invalid()
	}
	file := parts[0]
	body, err := file.Open()
	if err != nil {
		return "", domain.Unavailable(err)
	}
	defer func() {
		if err := body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close manager image upload failed: %v", err)
		}
	}()
	return c.service.Upload(ctx, kind, file.Filename, body, file.Size)
}
