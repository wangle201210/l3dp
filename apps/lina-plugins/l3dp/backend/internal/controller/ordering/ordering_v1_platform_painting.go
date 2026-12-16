// This file returns only the selected order reference image through a fixed authorized endpoint.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// PlatformPainting keeps errors structured and writes safe bitmap data only after business authorization.
func (c *ControllerV1) PlatformPainting(ctx context.Context, req *v1.PlatformPaintingReq) (*v1.PlatformPaintingRes, error) {
	out, err := c.pictures.Image(ctx, req.ID, req.Index, true)
	if err != nil {
		return nil, err
	}
	return nil, writePaintingImage(ctx, out)
}
