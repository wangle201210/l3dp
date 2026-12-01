// This file redirects stable merchant QR URLs without accepting arbitrary destinations.
package h5

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/h5/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
)

// Landing preserves only the validated source shop code and follows the current embedded manifest version.
func (c *ControllerV1) Landing(ctx context.Context, req *v1.LandingReq) (*v1.LandingRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	destination, err := c.service.Landing(ctx, req.ShopCode)
	if err != nil {
		return nil, err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.RedirectTo(destination, http.StatusFound)
	return nil, nil
}
