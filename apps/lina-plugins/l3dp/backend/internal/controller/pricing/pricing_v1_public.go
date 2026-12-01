// This file exposes only enabled public price choices to authenticated platform customers.

package pricing

import (
	"context"

	v1 "lina-plugin-l3dp/backend/api/pricing/v1"
)

// Public delegates self-read identity checks without granting any pricing management permission.
func (c *ControllerV1) Public(ctx context.Context, req *v1.PublicReq) (*v1.PublicRes, error) {
	out, err := c.service.GetPublic(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.PublicRes{Policy: out}, nil
}
