// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package payment

import (
	"context"

	"lina-plugin-l3dp/backend/api/payment/v1"
)

type IPaymentV1 interface {
	PlatformRefund(ctx context.Context, req *v1.PlatformRefundReq) (res *v1.PlatformRefundRes, err error)
	ReconcileRefund(ctx context.Context, req *v1.ReconcileRefundReq) (res *v1.ReconcileRefundRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error)
}
