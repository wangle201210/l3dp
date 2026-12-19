// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package support

import (
	"context"

	"lina-plugin-l3dp/backend/api/support/v1"
)

type ISupportV1 interface {
	PlatformAfterSale(ctx context.Context, req *v1.PlatformAfterSaleReq) (res *v1.PlatformAfterSaleRes, err error)
	CustomerTicketList(ctx context.Context, req *v1.CustomerTicketListReq) (res *v1.CustomerTicketListRes, err error)
	CustomerTicketDetail(ctx context.Context, req *v1.CustomerTicketDetailReq) (res *v1.CustomerTicketDetailRes, err error)
	CustomerMessageList(ctx context.Context, req *v1.CustomerMessageListReq) (res *v1.CustomerMessageListRes, err error)
	CustomerMessageCreate(ctx context.Context, req *v1.CustomerMessageCreateReq) (res *v1.CustomerMessageCreateRes, err error)
	CustomerTicketCreate(ctx context.Context, req *v1.CustomerTicketCreateReq) (res *v1.CustomerTicketCreateRes, err error)
	PlatformTicketList(ctx context.Context, req *v1.PlatformTicketListReq) (res *v1.PlatformTicketListRes, err error)
	PlatformTicketDetail(ctx context.Context, req *v1.PlatformTicketDetailReq) (res *v1.PlatformTicketDetailRes, err error)
	PlatformMessageList(ctx context.Context, req *v1.PlatformMessageListReq) (res *v1.PlatformMessageListRes, err error)
	PlatformMessageCreate(ctx context.Context, req *v1.PlatformMessageCreateReq) (res *v1.PlatformMessageCreateRes, err error)
	PlatformTicketUpdate(ctx context.Context, req *v1.PlatformTicketUpdateReq) (res *v1.PlatformTicketUpdateRes, err error)
	PlatformTicketUnread(ctx context.Context, req *v1.PlatformTicketUnreadReq) (res *v1.PlatformTicketUnreadRes, err error)
	PlatformTicketRead(ctx context.Context, req *v1.PlatformTicketReadReq) (res *v1.PlatformTicketReadRes, err error)
	CustomerReviewCreate(ctx context.Context, req *v1.CustomerReviewCreateReq) (res *v1.CustomerReviewCreateRes, err error)
	PlatformReviewList(ctx context.Context, req *v1.PlatformReviewListReq) (res *v1.PlatformReviewListRes, err error)
	PlatformReviewUpdate(ctx context.Context, req *v1.PlatformReviewUpdateReq) (res *v1.PlatformReviewUpdateRes, err error)
}
