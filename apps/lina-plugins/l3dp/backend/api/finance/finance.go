// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package finance

import (
	"context"

	"lina-plugin-l3dp/backend/api/finance/v1"
)

type IFinanceV1 interface {
	Generate(ctx context.Context, req *v1.GenerateReq) (res *v1.GenerateRes, err error)
	PlatformList(ctx context.Context, req *v1.PlatformListReq) (res *v1.PlatformListRes, err error)
	PlatformDetail(ctx context.Context, req *v1.PlatformDetailReq) (res *v1.PlatformDetailRes, err error)
	MarkPaid(ctx context.Context, req *v1.MarkPaidReq) (res *v1.MarkPaidRes, err error)
	MerchantList(ctx context.Context, req *v1.MerchantListReq) (res *v1.MerchantListRes, err error)
	MerchantDetail(ctx context.Context, req *v1.MerchantDetailReq) (res *v1.MerchantDetailRes, err error)
	Confirm(ctx context.Context, req *v1.ConfirmReq) (res *v1.ConfirmRes, err error)
}
