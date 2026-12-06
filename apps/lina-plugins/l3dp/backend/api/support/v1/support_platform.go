// This file declares support routes with host permissions and business-owned scope validation.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformTicketListReq declares a typed business-scoped request.
type PlatformTicketListReq struct {
	g.Meta     `path:"/platform/tickets" method:"get" tags:"打印客服" summary:"查询客服工单" dc:"查询客服工单；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:read"`
	Page       int                  `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize   int                  `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量，最多100" eg:"20"`
	Keyword    string               `json:"keyword" dc:"问题标题关键词" eg:"材料"`
	Status     support.TicketStatus `json:"status" dc:"open待处理、processing处理中、resolved已解决、closed已关闭，省略不过滤" eg:"open"`
	Kind       support.Kind         `json:"kind" dc:"consultation咨询、after_sale售后，省略不过滤" eg:"consultation"`
	OrderNo    string               `json:"orderNo" v:"max-length:40" dc:"关联订单号精确筛选，空不过滤" eg:"L3DP202612010001"`
	CustomerID int64                `json:"customerId" v:"min:0" dc:"客户主键筛选，0不过滤" eg:"1"`
	AssignedTo string               `json:"assignedTo" dc:"受理客服宿主用户域标识筛选，空不过滤" eg:"1"`
}

// PlatformTicketListRes returns only stable service projections.
type PlatformTicketListRes struct{ support.Page[support.Ticket] }

// PlatformTicketDetailReq declares a typed business-scoped request.
type PlatformTicketDetailReq struct {
	g.Meta `path:"/platform/tickets/{id}" method:"get" tags:"打印客服" summary:"查询工单与最近50条沟通" dc:"查询工单与最近50条沟通；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
}

// PlatformTicketDetailRes returns only stable service projections.
type PlatformTicketDetailRes struct{ support.Detail }

// PlatformMessageListReq declares a typed business-scoped request.
type PlatformMessageListReq struct {
	g.Meta   `path:"/platform/tickets/{id}/messages" method:"get" tags:"打印客服" summary:"加载更早沟通消息" dc:"加载更早沟通消息；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:read"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	BeforeID int64 `json:"beforeId" v:"min:0" dc:"上一页nextBeforeId，0从最新消息开始" eg:"100"`
	Limit    int   `json:"limit" d:"50" v:"between:1,100" dc:"消息数量上限" eg:"50"`
}

// PlatformMessageListRes returns only stable service projections.
type PlatformMessageListRes struct{ support.MessagePage }

// PlatformMessageCreateReq declares a typed business-scoped request.
type PlatformMessageCreateReq struct {
	g.Meta `path:"/platform/tickets/{id}/messages" method:"post" tags:"打印客服" summary:"发送客服沟通消息" dc:"发送纯文字客服沟通消息，正文必填且不支持附件；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	support.MessageInput
}

// PlatformMessageCreateRes returns only stable service projections.
type PlatformMessageCreateRes struct {
	ID int64 `json:"id" dc:"已发送或幂等复用的消息ID" eg:"1"`
}

// PlatformTicketUpdateReq declares a typed business-scoped request.
type PlatformTicketUpdateReq struct {
	g.Meta `path:"/platform/tickets/{id}" method:"put" tags:"打印客服" summary:"处理工单或指派客服" dc:"处理工单或指派客服；客户按当前会话自隔离，平台同时校验权限与数据范围。" permission:"l3dp:support:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	support.UpdateInput
}

// PlatformTicketUpdateRes returns only stable service projections.
type PlatformTicketUpdateRes struct{}
