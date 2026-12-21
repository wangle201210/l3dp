// This file stages an avatar using the same multipart checks as QR uploads.

package accountmanager

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// UploadAvatar returns only the candidate ID; saving the contact card publishes it.
func (c *ControllerV1) UploadAvatar(ctx context.Context, _ *v1.UploadAvatarReq) (*v1.UploadAvatarRes, error) {
	id, err := c.uploadImage(ctx, service.Avatar)
	if err != nil {
		return nil, err
	}
	return &v1.UploadAvatarRes{FileID: id}, nil
}
