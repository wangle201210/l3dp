// This file implements the Create route through the shared business service.

package payment

import (
	"context"
	"github.com/gogf/gf/v2/frame/g"
	v1 "lina-plugin-l3dp/backend/api/payment/v1"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// Create preserves typed responses and route-owned data scope.
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	in := payment.CreateInput{Channel: req.Channel}
	if req.Channel == integration.ChannelH5 {
		r := g.RequestFromCtx(ctx)
		if r == nil {
			return nil, domain.Invalid()
		}
		ip, err := c.service.PayerIP(ctx, r.RemoteAddr, r.Header)
		if err != nil {
			return nil, err
		}
		in.ClientIP = ip
	}
	out, err := c.service.Create(ctx, req.ID, in)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Payment: out}, nil
}
