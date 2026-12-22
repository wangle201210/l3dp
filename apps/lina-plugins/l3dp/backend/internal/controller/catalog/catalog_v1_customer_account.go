// Handle one protected customer account request without caching personal data.

package catalog

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/domain"

	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// CustomerAccount delegates authorization and state validation to the shared login service.
func (c *ControllerV1) CustomerAccount(ctx context.Context, req *v1.CustomerAccountReq) (res *v1.CustomerAccountRes, err error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	out, err := c.login.CustomerAccount(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerAccountRes{Account: out}, nil
}
