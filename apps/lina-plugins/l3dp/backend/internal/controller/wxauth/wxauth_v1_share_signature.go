// This file issues a no-store Web SDK response for a public H5 page, without creating a login session.

package wxauth

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/wxauth/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// ShareSignature requires a JSON body so the original page query stays out of the API URL.
func (c *ControllerV1) ShareSignature(ctx context.Context, req *v1.ShareSignatureReq) (*v1.ShareSignatureRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	var body v1.ShareSignatureReq
	if r.URL.RawQuery != "" || json.Unmarshal(r.GetBody(), &body) != nil || body.PageURL == "" || body.PageURL != req.PageURL {
		return nil, domain.Invalid()
	}
	cfg, err := c.service.ShareSignature(ctx, req.PageURL)
	if err != nil {
		return nil, err
	}
	return &v1.ShareSignatureRes{WechatAddressConfig: cfg}, nil
}
