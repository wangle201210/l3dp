// This file records a platform-authorized factory handoff through the logistics owner.
package logistics

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/logistics/v1"
)

// Handover never turns a factory confirmation into a carrier pickup or completed order.
func (c *ControllerV1) Handover(ctx context.Context, req *v1.HandoverReq) (*v1.HandoverRes, error) {
	if err := c.service.Handover(ctx, req.ID); err != nil {
		return nil, err
	}
	return &v1.HandoverRes{}, nil
}
