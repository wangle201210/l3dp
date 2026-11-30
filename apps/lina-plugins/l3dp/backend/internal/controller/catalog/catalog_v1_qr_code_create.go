// This file generates a real shop code after the official permission middleware loads the platform actor's data scope.

package catalog

import (
	"context"
	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// QRCodeCreate delegates provider integration and business authorization to the shared code service.
func (c *ControllerV1) QRCodeCreate(ctx context.Context, req *v1.QRCodeCreateReq) (*v1.QRCodeCreateRes, error) {
	if err := c.codes.Generate(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.QRCodeCreateRes{}, nil
}
