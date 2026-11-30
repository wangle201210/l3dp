// This file delegates PlatformReviewUpdate to the injected scoped support service.

package support

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/support/v1"
)

// PlatformReviewUpdate returns a stable API projection without exposing persistence models.
func (c *ControllerV1) PlatformReviewUpdate(ctx context.Context, req *v1.PlatformReviewUpdateReq) (*v1.PlatformReviewUpdateRes, error) {
	if err := c.service.Moderate(ctx, req.ID, req.ModerateInput); err != nil {
		return nil, err
	}
	return &v1.PlatformReviewUpdateRes{}, nil
}
