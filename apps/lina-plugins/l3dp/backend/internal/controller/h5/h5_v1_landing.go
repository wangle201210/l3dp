// This file serves the public H5 document without moving the browser to a versioned resource URL.
package h5

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/h5/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"net/http"
)

// Landing validates the optional merchant source while the client owns fragment routes and one-time login handoff.
func (c *ControllerV1) Landing(ctx context.Context, req *v1.LandingReq) (*v1.LandingRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil || (req.ShopCode != "" && !h5url.ValidShopCode(req.ShopCode)) {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	r.Response.WriteStatus(http.StatusOK, c.page)
	return nil, nil
}
