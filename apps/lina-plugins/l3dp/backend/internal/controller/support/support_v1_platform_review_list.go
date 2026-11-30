// This file delegates PlatformReviewList to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformReviewList returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformReviewList(ctx context.Context, req *v1.PlatformReviewListReq) (*v1.PlatformReviewListRes, error) {
	out, err := c.service.Reviews(ctx, service.ReviewQuery{Page: req.Page, PageSize: req.PageSize, OrderID: req.OrderID, CustomerID: req.CustomerID, Visibility: req.Visibility})
	if err != nil {
		return nil, err
	}
	return &v1.PlatformReviewListRes{Page: out}, nil
}
