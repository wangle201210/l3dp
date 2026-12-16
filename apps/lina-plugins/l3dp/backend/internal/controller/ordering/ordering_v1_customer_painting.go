// This file returns only the selected order reference image through a fixed authorized endpoint.

package ordering

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
)

// CustomerPainting keeps errors structured and writes safe bitmap data only after business authorization.
func (c *ControllerV1) CustomerPainting(ctx context.Context, req *v1.CustomerPaintingReq) (*v1.CustomerPaintingRes, error) {
	out, err := c.pictures.Image(ctx, req.ID, req.Index, false)
	if err != nil {
		return nil, err
	}
	return nil, writePaintingImage(ctx, out)
}
