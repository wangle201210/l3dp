// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package logistics

import (
	"context"

	"lina-plugin-l3dp/backend/api/logistics/v1"
)

type ILogisticsV1 interface {
	ReprintException(ctx context.Context, req *v1.ReprintExceptionReq) (res *v1.ReprintExceptionRes, err error)
	PlatformGet(ctx context.Context, req *v1.PlatformGetReq) (res *v1.PlatformGetRes, err error)
	MerchantGet(ctx context.Context, req *v1.MerchantGetReq) (res *v1.MerchantGetRes, err error)
	CustomerGet(ctx context.Context, req *v1.CustomerGetReq) (res *v1.CustomerGetRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	Retry(ctx context.Context, req *v1.RetryReq) (res *v1.RetryRes, err error)
	Cancel(ctx context.Context, req *v1.CancelReq) (res *v1.CancelRes, err error)
	Handover(ctx context.Context, req *v1.HandoverReq) (res *v1.HandoverRes, err error)
}
