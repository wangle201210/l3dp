// Bind only the currently authenticated customer, with the pending browser ticket.

package catalog

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/api/catalog/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
	"net/http"
)

// BindWechat consumes a verified identity only after the host verifies a mobile account.
func (c *ControllerV1) BindWechat(ctx context.Context, req *v1.BindWechatReq) (*v1.BindWechatRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	cookie, err := r.Request.Cookie(wxauth.ChoiceCookieName)
	if err != nil {
		return nil, domain.Denied()
	}
	if err = c.login.Bind(ctx, cookie.Value, req.State); err != nil {
		return nil, err
	}
	http.SetCookie(r.Response.Writer, c.login.ChoiceCookie(ctx, ""))
	return &v1.BindWechatRes{}, nil
}
