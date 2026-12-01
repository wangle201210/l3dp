// This file starts browser-bound WeChat authorization without issuing plugin sessions.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	v1 "lina-plugin-l3dp/backend/api/wxauth/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
)

// Authorize emits the protocol-owned CSRF cookie and the official authorization redirect.
func (c *ControllerV1) Authorize(ctx context.Context, req *v1.AuthorizeReq) (*v1.AuthorizeRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	out, err := c.service.Authorize(ctx, req.ShopCode)
	if err != nil {
		http.SetCookie(r.Response.Writer, c.service.ClearCookie(ctx))
		return nil, c.failure(r, err)
	}
	http.SetCookie(r.Response.Writer, out.Cookie)
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.RedirectTo(out.URL, http.StatusFound)
	return nil, nil
}

// failure redirects browser failures using only service-defined, bounded error codes.
func (c *ControllerV1) failure(r *ghttp.Request, cause error) error {
	target, err := c.service.FailureURL(r.Context(), cause)
	if err != nil {
		return err
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	r.Response.RedirectTo(target, http.StatusSeeOther)
	return nil
}
