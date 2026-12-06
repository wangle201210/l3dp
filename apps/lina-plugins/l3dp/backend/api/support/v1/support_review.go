// This file declares support routes with host permissions and business-owned scope validation.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// CustomerReviewCreateReq declares a typed business-scoped request.
type CustomerReviewCreateReq struct {
	g.Meta `path:"/customer/orders/{id}/review" method:"post" tags:"打印客服" summary:"评价本人已完成订单" dc:"评价本人已完成订单；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	support.ReviewInput
}

// CustomerReviewCreateRes returns only stable service projections.
type CustomerReviewCreateRes struct {
	ID int64 `json:"id" dc:"评价ID，重复同内容返回原ID" eg:"1"`
}

// PlatformReviewListReq declares a typed business-scoped request.
type PlatformReviewListReq struct {
	g.Meta     `path:"/platform/reviews" method:"get" tags:"打印客服" summary:"查询订单评价" dc:"查询订单评价；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:read"`
	Page       int                `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize   int                `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	OrderNo    string             `json:"orderNo" v:"max-length:40" dc:"订单号精确筛选，空不过滤" eg:"L3DP202612010001"`
	CustomerID int64              `json:"customerId" v:"min:0" dc:"客户筛选，0不过滤" eg:"1"`
	Visibility support.Visibility `json:"visibility" dc:"visible展示、hidden隐藏，省略不过滤" eg:"visible"`
}

// PlatformReviewListRes returns only stable service projections.
type PlatformReviewListRes struct{ support.Page[support.Review] }

// PlatformReviewUpdateReq declares a typed business-scoped request.
type PlatformReviewUpdateReq struct {
	g.Meta `path:"/platform/reviews/{id}" method:"put" tags:"打印客服" summary:"回复或隐藏评价" dc:"回复或隐藏评价；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"评价ID" eg:"1"`
	support.ModerateInput
}

// PlatformReviewUpdateRes returns only stable service projections.
type PlatformReviewUpdateRes struct{}
