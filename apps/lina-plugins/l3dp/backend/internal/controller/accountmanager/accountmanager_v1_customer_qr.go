// This file returns only the currently saved contact image through a fixed authorized endpoint.

package accountmanager

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
)

// CustomerQR keeps errors structured and writes safe bitmap data only after business authorization.
func (c *ControllerV1) CustomerQR(ctx context.Context, _ *v1.CustomerQRReq) (*v1.CustomerQRRes, error) {
	out, err := c.service.QRCode(ctx, false)
	if err != nil {
		return nil, err
	}
	return nil, writeImage(ctx, out)
}
