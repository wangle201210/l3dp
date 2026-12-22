// Handle one protected customer account request without caching personal data.

package catalog

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/domain"

	"lina-plugin-l3dp/backend/api/catalog/v1"
)

// CustomerRelease delegates authorization and state validation to the shared login service.
func (c *ControllerV1) CustomerRelease(ctx context.Context, req *v1.CustomerReleaseReq) (res *v1.CustomerReleaseRes, err error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Cache-Control", "no-store")
	// GoFrame converts strings and numbers to booleans. An invalid flag must never retire the phone.
	var body struct {
		ReleaseMobile *bool  `json:"releaseMobile"`
		Version       string `json:"version"`
	}
	if json.Unmarshal(r.GetBody(), &body) != nil || body.ReleaseMobile == nil || body.Version != req.Version || req.ReleaseMobile == nil || *body.ReleaseMobile != *req.ReleaseMobile {
		return nil, domain.Invalid()
	}
	if err := c.login.ReleaseAccount(ctx, req.ID, req.Version, *req.ReleaseMobile); err != nil {
		return nil, err
	}
	return &v1.CustomerReleaseRes{}, nil
}
