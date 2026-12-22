// Handle one protected customer account request without caching personal data.

package catalog

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/domain"

	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// CustomerOpenID delegates authorization and state validation to the shared login service.
func (c *ControllerV1) CustomerOpenID(ctx context.Context, req *v1.CustomerOpenIDReq) (res *v1.CustomerOpenIDRes, err error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	id, err := c.login.CustomerOpenID(ctx, req.ID, req.Version)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerOpenIDRes{OpenID: id}, nil
}
