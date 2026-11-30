// This file delegates MemberPut to the shared catalog service.

package catalog

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/catalog/v1"
)

// MemberPut returns a validated API projection without exposing persistence models.
func (c *ControllerV1) MemberPut(ctx context.Context, req *v1.MemberPutReq) (*v1.MemberPutRes, error) {
	if err := c.service.SetMember(ctx, req.ID, req.MemberInput); err != nil {
		return nil, err
	}
	return &v1.MemberPutRes{}, nil
}
