// This endpoint finishes independent WeChat onboarding without exposing the verified identity ticket.

package wxauth

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/api/wxauth/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"net/http"
)

// Continue returns a one-use host handoff and expires the pending choice.
func (c *ControllerV1) Continue(ctx context.Context, req *v1.ContinueReq) (*v1.ContinueRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Request.Cookie(wxauth.ChoiceCookieName)
	if err != nil {
		return nil, domain.Denied()
	}
	handoff, err := c.service.Continue(ctx, cookie.Value, req.State)
	if err != nil {
		return nil, err
	}
	http.SetCookie(r.Response.Writer, c.service.ChoiceCookie(ctx, ""))
	return &v1.ContinueRes{Handoff: handoff}, nil
}
