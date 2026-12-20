// This file provides customer-only WeChat address picker initialization without saving an address.

package catalog

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// WechatAddressSignature returns only the short-lived public JS-SDK parameters.
func (c *ControllerV1) WechatAddressSignature(ctx context.Context, req *v1.WechatAddressSignatureReq) (*v1.WechatAddressSignatureRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	cfg, err := c.login.AddressSignature(ctx, req.PageURL)
	if err != nil {
		return nil, err
	}
	return &v1.WechatAddressSignatureRes{WechatAddressConfig: cfg}, nil
}
