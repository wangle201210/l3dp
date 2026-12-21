// This file forwards the Public endpoint to the business owner without accepting account or storage identities.

package accountmanager

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/accountmanager/v1"
)

// Public preserves the typed public contract and route-owned access boundary.
func (c *ControllerV1) Public(ctx context.Context, req *v1.PublicReq) (*v1.PublicRes, error) {
	out, err := c.service.Public(ctx)
	if err != nil {
		return nil, err
	}
	// Contact visibility can change independently of the current browser session.
	if r := g.RequestFromCtx(ctx); r != nil {
		r.Response.Header().Set("Cache-Control", "private, no-store")
	}
	return &v1.PublicRes{Contact: out}, nil
}
