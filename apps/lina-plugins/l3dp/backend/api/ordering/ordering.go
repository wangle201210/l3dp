// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package ordering

import (
	"context"

	"lina-plugin-l3dp/backend/api/ordering/v1"
)

type IOrderingV1 interface {
	ExpectedShipment(ctx context.Context, req *v1.ExpectedShipmentReq) (res *v1.ExpectedShipmentRes, err error)
	Export(ctx context.Context, req *v1.ExportReq) (res *v1.ExportRes, err error)
	ReviewModel(ctx context.Context, req *v1.ReviewModelReq) (res *v1.ReviewModelRes, err error)
	PaintingUpload(ctx context.Context, req *v1.PaintingUploadReq) (res *v1.PaintingUploadRes, err error)
	CustomerPainting(ctx context.Context, req *v1.CustomerPaintingReq) (res *v1.CustomerPaintingRes, err error)
	PlatformPainting(ctx context.Context, req *v1.PlatformPaintingReq) (res *v1.PlatformPaintingRes, err error)
	PaintingQuote(ctx context.Context, req *v1.PaintingQuoteReq) (res *v1.PaintingQuoteRes, err error)
	PlatformUnread(ctx context.Context, req *v1.PlatformUnreadReq) (res *v1.PlatformUnreadRes, err error)
	MerchantUnread(ctx context.Context, req *v1.MerchantUnreadReq) (res *v1.MerchantUnreadRes, err error)
	PlatformRead(ctx context.Context, req *v1.PlatformReadReq) (res *v1.PlatformReadRes, err error)
	MerchantRead(ctx context.Context, req *v1.MerchantReadReq) (res *v1.MerchantReadRes, err error)
	PlatformList(ctx context.Context, req *v1.PlatformListReq) (res *v1.PlatformListRes, err error)
	PlatformDetail(ctx context.Context, req *v1.PlatformDetailReq) (res *v1.PlatformDetailRes, err error)
	MerchantList(ctx context.Context, req *v1.MerchantListReq) (res *v1.MerchantListRes, err error)
	MerchantDetail(ctx context.Context, req *v1.MerchantDetailReq) (res *v1.MerchantDetailRes, err error)
	CustomerList(ctx context.Context, req *v1.CustomerListReq) (res *v1.CustomerListRes, err error)
	CustomerDetail(ctx context.Context, req *v1.CustomerDetailReq) (res *v1.CustomerDetailRes, err error)
	PlatformComplete(ctx context.Context, req *v1.PlatformCompleteReq) (res *v1.PlatformCompleteRes, err error)
	CustomerComplete(ctx context.Context, req *v1.CustomerCompleteReq) (res *v1.CustomerCompleteRes, err error)
	Place(ctx context.Context, req *v1.PlaceReq) (res *v1.PlaceRes, err error)
	Review(ctx context.Context, req *v1.ReviewReq) (res *v1.ReviewRes, err error)
	Assign(ctx context.Context, req *v1.AssignReq) (res *v1.AssignRes, err error)
	Progress(ctx context.Context, req *v1.ProgressReq) (res *v1.ProgressRes, err error)
	Refund(ctx context.Context, req *v1.RefundReq) (res *v1.RefundRes, err error)
}
