// This file starts a separate consent flow for a linked customer without changing the current session.

package catalog

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/api/catalog/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
)

// WechatProfile keeps the signed OAuth state in a server-issued cookie.
func (c *ControllerV1) WechatProfile(ctx context.Context, _ *v1.WechatProfileReq) (*v1.WechatProfileRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	out, err := c.login.ProfileAuthorization(ctx)
	if err != nil {
		return nil, err
	}
	http.SetCookie(r.Response.Writer, out.Cookie)
	r.Response.Header().Set("Cache-Control", "no-store")
	return &v1.WechatProfileRes{URL: out.URL}, nil
}
