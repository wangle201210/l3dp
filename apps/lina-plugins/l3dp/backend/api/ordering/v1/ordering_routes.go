// This file declares typed printing business routes with host authentication and explicit business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// PlatformListReq queries only its route-selected business scope.
type PlatformListReq struct {
	g.Meta   `path:"/platform/orders" method:"get" tags:"打印订单" summary:"订单列表" dc:"分页查询当前角色可见的订单，范围由会话注入。" permission:"l3dp:orders:read"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	Status   string `json:"status" dc:"商业状态，省略不过滤" eg:"pending_review"`
	Keyword  string `json:"keyword" dc:"订单号关键词" eg:"O"`
	ShopID   int64  `json:"shopId" dc:"商户筛选，与会话范围取交集" eg:"1"`
}

// PlatformListRes returns one bounded order page.
type PlatformListRes struct{ service.Page }

// PlatformDetailReq reads a visible order with immutable lines and events.
type PlatformDetailReq struct {
	g.Meta `path:"/platform/orders/{id}" method:"get" tags:"打印订单" summary:"订单详情" dc:"查询可见订单和最多100条明细、100条近期业务事件。" permission:"l3dp:orders:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// PlatformDetailRes returns stable order projections.
type PlatformDetailRes struct{ service.Detail }

// MerchantListReq queries only its route-selected business scope.
type MerchantListReq struct {
	g.Meta   `path:"/shop/orders" method:"get" tags:"打印订单" summary:"订单列表" dc:"分页查询当前角色可见的订单，范围由会话注入。" permission:"l3dp:shop:view"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	Status   string `json:"status" dc:"商业状态，省略不过滤" eg:"pending_review"`
	Keyword  string `json:"keyword" dc:"订单号关键词" eg:"O"`
	ShopID   int64  `json:"shopId" dc:"商户筛选，与会话范围取交集" eg:"1"`
}

// MerchantListRes returns one bounded order page.
type MerchantListRes struct{ service.Page }

// MerchantDetailReq reads a visible order with immutable lines and events.
type MerchantDetailReq struct {
	g.Meta `path:"/shop/orders/{id}" method:"get" tags:"打印订单" summary:"订单详情" dc:"查询可见订单和最多100条明细、100条近期业务事件。" permission:"l3dp:shop:view"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// MerchantDetailRes returns stable order projections.
type MerchantDetailRes struct{ service.Detail }

// CustomerListReq queries only its route-selected business scope.
type CustomerListReq struct {
	g.Meta   `path:"/customer/orders" method:"get" tags:"打印订单" summary:"订单列表" dc:"分页查询当前角色可见的订单，范围由会话注入。"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	Status   string `json:"status" dc:"商业状态，省略不过滤" eg:"pending_review"`
	Keyword  string `json:"keyword" dc:"订单号关键词" eg:"O"`
	ShopID   int64  `json:"shopId" dc:"商户筛选，与会话范围取交集" eg:"1"`
}

// CustomerListRes returns one bounded order page.
type CustomerListRes struct{ service.Page }

// CustomerDetailReq reads a visible order with immutable lines and events.
type CustomerDetailReq struct {
	g.Meta `path:"/customer/orders/{id}" method:"get" tags:"打印订单" summary:"订单详情" dc:"查询可见订单和最多100条明细、100条近期业务事件。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// CustomerDetailRes returns stable order projections.
type CustomerDetailRes struct{ service.Detail }

// PlatformCompleteReq explicitly confirms an actually signed order.
type PlatformCompleteReq struct {
	g.Meta  `path:"/platform/orders/{id}/completion" method:"put" tags:"打印订单" summary:"确认订单完成" dc:"仅物流已签收订单可由客户或平台确认，不自动倒计时。" permission:"l3dp:orders:write"`
	ID      int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version int   `json:"version" v:"min:0" dc:"当前版本" eg:"0"`
}

// PlatformCompleteRes acknowledges confirmation.
type PlatformCompleteRes struct{}

// CustomerCompleteReq explicitly confirms an actually signed order.
type CustomerCompleteReq struct {
	g.Meta  `path:"/customer/orders/{id}/completion" method:"put" tags:"打印订单" summary:"确认订单完成" dc:"仅物流已签收订单可由客户或平台确认，不自动倒计时。"`
	ID      int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version int   `json:"version" v:"min:0" dc:"当前版本" eg:"0"`
}

// CustomerCompleteRes acknowledges confirmation.
type CustomerCompleteRes struct{}

// PlaceReq contains confirmed selections, never trusted server snapshots.
type PlaceReq struct {
	g.Meta `path:"/customer/orders" method:"post" tags:"打印订单" summary:"确认报价下单" dc:"复核本人模型、材料、地址与逐项确认金额，相同幂等键不同请求被拒绝。"`
	service.PlaceInput
}

// PlaceRes identifies the fixed commercial order.
type PlaceRes struct{ service.Order }

// ReviewReq decides only a paid pending-review order.
type ReviewReq struct {
	g.Meta   `path:"/platform/orders/{id}/review" method:"put" tags:"打印订单" summary:"人工审图" dc:"通过后不可退款，驳回自动全额退款，与客户未审退款互斥。" permission:"l3dp:orders:review"`
	ID       int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version  int    `json:"version" v:"min:0" dc:"订单版本" eg:"0"`
	Approved bool   `json:"approved" dc:"true通过，false驳回" eg:"true"`
	Note     string `json:"note" v:"length:0,1000" dc:"审图意见，驳回必填" eg:"可生产"`
}

// ReviewRes acknowledges the persisted review decision.
type ReviewRes struct{}

// AssignReq coordinates one factory before production.
type AssignReq struct {
	g.Meta    `path:"/platform/orders/{id}/factory" method:"put" tags:"打印订单" summary:"分配生产工厂" dc:"仅待生产订单可分配工厂，保留改派业务事件。" permission:"l3dp:orders:write"`
	ID        int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version   int    `json:"version" v:"min:0" dc:"订单版本" eg:"0"`
	FactoryID int64  `json:"factoryId" v:"required|min:1" dc:"有效工厂主键" eg:"1"`
	Note      string `json:"note" v:"length:0,1000" dc:"分配或改派说明" eg:"合作工厂"`
}

// AssignRes acknowledges the current factory update.
type AssignRes struct{}

// ProgressReq permits only production start or finish.
type ProgressReq struct {
	g.Meta  `path:"/platform/orders/{id}/production" method:"put" tags:"打印订单" summary:"更新生产进度" dc:"只允许待生产到生产中、生产中到待发货。" permission:"l3dp:orders:write"`
	ID      int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Version int    `json:"version" v:"min:0" dc:"版本" eg:"0"`
	Status  string `json:"status" v:"required|in:producing,pending_shipment" dc:"producing生产中，pending_shipment待发货" eg:"producing"`
}

// ProgressRes acknowledges the commercial transition.
type ProgressRes struct{}

// RefundReq obtains the customer's pre-review full-refund qualification.
type RefundReq struct {
	g.Meta `path:"/customer/orders/{id}/refund" method:"post" tags:"打印订单" summary:"审图前全额退款" dc:"只允许当前客户未审已付款订单，审核通过一律拒绝。"`
	ID     int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Note   string `json:"note" v:"length:0,1000" dc:"取消原因" eg:"不再需要"`
}

// RefundRes acknowledges the one persisted refund.
type RefundRes struct{}
