// This file implements the Review route through the shared business service.

package ordering

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/ordering/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Review preserves typed responses and route-owned data scope.
func (c *ControllerV1) Review(ctx context.Context, req *v1.ReviewReq) (*v1.ReviewRes, error) {
	// GoFrame coerces absent or non-boolean input into a decision. Require an explicit
	// JSON boolean before approval can authorize production or rejection can trigger a refund.
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	approved, ok := r.Get("approved").Val().(bool)
	if !ok || approved != req.Approved {
		return nil, domain.Invalid()
	}
	if err := c.service.Review(ctx, req.ID, req.Version, req.Approved, req.Note); err != nil {
		return nil, err
	}
	return &v1.ReviewRes{}, nil
}
