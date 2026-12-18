// This file sends only an official one-use handoff code to the H5 application.
package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/wxauth/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"net/http"
)

// Callback clears browser state even on failure and never places a host token in a URL.
func (c *ControllerV1) Callback(ctx context.Context, req *v1.CallbackReq) (*v1.CallbackRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("Referrer-Policy", "no-referrer")
	cookie, err := r.Request.Cookie(wxauth.StateCookieName)
	http.SetCookie(r.Response.Writer, c.service.ClearCookie(ctx))
	if err != nil {
		return nil, c.failure(r, domain.Denied())
	}
	destination, err := c.service.Callback(ctx, req.Code, req.State, cookie.Value)
	if err != nil {
		return nil, c.failure(r, err)
	}
	if destination.Choice != nil {
		http.SetCookie(r.Response.Writer, destination.Choice)
	}
	r.Response.RedirectTo(destination.URL, http.StatusSeeOther)
	return nil, nil
}
