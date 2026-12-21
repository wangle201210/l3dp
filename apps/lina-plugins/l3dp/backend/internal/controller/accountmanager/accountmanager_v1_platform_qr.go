// This file returns only the currently saved contact image through a fixed authorized endpoint.

package accountmanager

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// PlatformQR keeps errors structured and writes safe bitmap data only after business authorization.
func (c *ControllerV1) PlatformQR(ctx context.Context, _ *v1.PlatformQRReq) (*v1.PlatformQRRes, error) {
	out, err := c.service.PublishedImage(ctx, service.QRCode, true)
	if err != nil {
		return nil, err
	}
	return nil, writeImage(ctx, out)
}
