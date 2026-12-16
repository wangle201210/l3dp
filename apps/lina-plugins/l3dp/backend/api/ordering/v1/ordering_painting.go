// This file defines private order reference images and a one-time platform painting quote.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PaintingUploadReq stores one customer-owned image candidate.
type PaintingUploadReq struct {
	g.Meta `path:"/customer/painting-images" method:"post" mime:"multipart/form-data" tags:"打印订单" summary:"上传上色效果图" dc:"已注册客户通过file上传一张PNG或JPEG效果图，最大5MiB。"`
}

// PaintingUploadRes returns an opaque candidate, never a storage path.
type PaintingUploadRes struct {
	FileID string `json:"fileId" dc:"本人下单选择上色时可引用的效果图标识" eg:"0123456789abcdef0123456789abcdef"`
}

// PaintingImage identifies a position in a scoped order, not a host file.
type PaintingImage struct {
	ID    int64 `json:"id" v:"required|min:1" dc:"订单主键" eg:"1"`
	Index int   `json:"index" v:"required|between:1,3" dc:"本单效果图序号，从1开始" eg:"1"`
}

// CustomerPaintingReq reads only images of the current customer's order.
type CustomerPaintingReq struct {
	g.Meta `path:"/customer/orders/{id}/painting-images/{index}" method:"get" mime:"image/png,image/jpeg" tags:"打印订单" summary:"查看上色效果图" dc:"按本人订单和序号返回私有图片。"`
	PaintingImage
}

// CustomerPaintingRes is streamed as a raster image.
type CustomerPaintingRes struct{}

// PlatformPaintingReq reads order images for authorized staff.
type PlatformPaintingReq struct {
	g.Meta `path:"/platform/orders/{id}/painting-images/{index}" method:"get" mime:"image/png,image/jpeg" tags:"打印订单" summary:"平台查看上色效果图" dc:"按平台可见订单及序号返回私有图片。" permission:"l3dp:orders:read"`
	PaintingImage
}

// PlatformPaintingRes is streamed as a raster image.
type PlatformPaintingRes struct{}

// PaintingQuoteReq sets the whole-order fee under optimistic concurrency control.
type PaintingQuoteReq struct {
	g.Meta    `path:"/platform/orders/{id}/painting-quote" method:"put" tags:"打印订单" summary:"确认上色报价" dc:"仅待上色报价订单允许确认一次，合并计入订单应付并转待支付。" permission:"l3dp:orders:review"`
	ID        int64 `json:"id" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version   int   `json:"version" v:"min:0" dc:"订单当前版本号" eg:"1"`
	AmountFen int64 `json:"amountFen" v:"required|integer|between:1,1000000000" dc:"整单上色费，单位分，必须为正整数" eg:"2500"`
}

// PaintingQuoteRes confirms the transition.
type PaintingQuoteRes struct{}
