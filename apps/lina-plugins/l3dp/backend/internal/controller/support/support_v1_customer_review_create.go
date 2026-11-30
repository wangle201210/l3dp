// This file delegates CustomerReviewCreate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// CustomerReviewCreate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) CustomerReviewCreate(ctx context.Context, req *v1.CustomerReviewCreateReq) (*v1.CustomerReviewCreateRes, error) {
	id, err := c.service.Review(ctx, req.ID, req.ReviewInput)
	if err != nil {
		return nil, err
	}
	return &v1.CustomerReviewCreateRes{ID: id}, nil
}
