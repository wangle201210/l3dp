// This file delegates explicit provider-backed reconciliation without trusting operator-entered outcome facts.
package payment

import (
	"context"
	v1 "lina-plugin-l3dp/backend/api/payment/v1"
)

// ReconcileRefund acknowledges only a verified same-payment full refund.
func (c *ControllerV1) ReconcileRefund(ctx context.Context, req *v1.ReconcileRefundReq) (*v1.ReconcileRefundRes, error) {
	if err := c.service.ReconcileRefund(ctx, req.ID, req.Version, req.RefundNo); err != nil {
		return nil, err
	}
	return &v1.ReconcileRefundRes{}, nil
}
