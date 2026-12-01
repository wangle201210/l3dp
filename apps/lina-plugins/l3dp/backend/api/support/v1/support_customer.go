// This file declares support routes with host permissions and business-owned scope validation.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// CustomerTicketListReq declares a typed business-scoped request.
type CustomerTicketListReq struct {
	g.Meta   `path:"/customer/tickets" method:"get" tags:"打印客服" summary:"查询客服工单" dc:"查询客服工单；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	Page     int                  `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int                  `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量，最多100" eg:"20"`
	Keyword  string               `json:"keyword" dc:"问题标题关键词" eg:"材料"`
	Status   support.TicketStatus `json:"status" dc:"open待处理、processing处理中、resolved已解决、closed已关闭，省略不过滤" eg:"open"`
	Kind     support.Kind         `json:"kind" dc:"consultation咨询、after_sale售后，省略不过滤" eg:"consultation"`
	OrderID  int64                `json:"orderId" v:"min:0" dc:"关联订单筛选，0不过滤" eg:"1"`
}

// CustomerTicketListRes returns only stable service projections.
type CustomerTicketListRes struct{ support.Page[support.Ticket] }

// CustomerTicketDetailReq declares a typed business-scoped request.
type CustomerTicketDetailReq struct {
	g.Meta `path:"/customer/tickets/{id}" method:"get" tags:"打印客服" summary:"查询工单与最近50条沟通" dc:"查询工单与最近50条沟通；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
}

// CustomerTicketDetailRes returns only stable service projections.
type CustomerTicketDetailRes struct{ support.Detail }

// CustomerMessageListReq declares a typed business-scoped request.
type CustomerMessageListReq struct {
	g.Meta   `path:"/customer/tickets/{id}/messages" method:"get" tags:"打印客服" summary:"加载更早沟通消息" dc:"加载更早沟通消息；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	BeforeID int64 `json:"beforeId" v:"min:0" dc:"上一页nextBeforeId，0从最新消息开始" eg:"100"`
	Limit    int   `json:"limit" d:"50" v:"between:1,100" dc:"消息数量上限" eg:"50"`
}

// CustomerMessageListRes returns only stable service projections.
type CustomerMessageListRes struct{ support.MessagePage }

// CustomerMessageCreateReq declares a typed business-scoped request.
type CustomerMessageCreateReq struct {
	g.Meta `path:"/customer/tickets/{id}/messages" method:"post" tags:"打印客服" summary:"发送客服沟通消息" dc:"发送纯文字客服沟通消息，正文必填且不支持附件；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	support.MessageInput
}

// CustomerMessageCreateRes returns only stable service projections.
type CustomerMessageCreateRes struct {
	ID int64 `json:"id" dc:"已发送或幂等复用的消息ID" eg:"1"`
}

// CustomerTicketCreateReq declares a typed business-scoped request.
type CustomerTicketCreateReq struct {
	g.Meta `path:"/customer/tickets" method:"post" tags:"打印客服" summary:"创建咨询或售后工单" dc:"创建咨询或售后工单及必填的首条纯文字消息，不支持附件；客户按当前会话自隔离，平台同时校验权限与数据范围。"`
	support.CreateInput
}

// CustomerTicketCreateRes returns only stable service projections.
type CustomerTicketCreateRes struct {
	ID int64 `json:"id" dc:"新建工单ID" eg:"1"`
}
