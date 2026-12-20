// Platform support attention is independent of order activity. Only PUT advances a cursor.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformTicketUnreadReq reads the newest outstanding customer message without its content.
type PlatformTicketUnreadReq struct {
	g.Meta   `path:"/platform/tickets/unread" method:"get" tags:"打印客服" summary:"客服未读提醒" dc:"返回当前平台账号的最新未读及可选的当前页未读工单与客户消息编号，不含正文。" permission:"l3dp:support:read"`
	Page     int                  `json:"page" d:"1" v:"min:1" dc:"当前工单页码，从1开始，默认1" eg:"1"`
	PageSize int                  `json:"pageSize" v:"between:0,100" dc:"省略或0只读取全局摘要，1至100同时查询筛选后的工单页编号，超限拒绝" eg:"10"`
	Keyword  string               `json:"keyword" dc:"工单标题关键词，省略不过滤" eg:"材料"`
	Status   support.TicketStatus `json:"status" dc:"open待处理、processing处理中、resolved已解决、closed已关闭，省略不过滤" eg:"open"`
	Kind     support.Kind         `json:"kind" dc:"consultation咨询、after_sale售后，省略不过滤" eg:"consultation"`
	OrderNo  string               `json:"orderNo" v:"max-length:40" dc:"精确匹配订单号，省略不过滤" eg:"L3DP202612010001"`
}

// PlatformTicketUnreadRes uses zero IDs when all tickets are read.
type PlatformTicketUnreadRes struct{ support.AttentionSummary }

// PlatformTicketReadReq acknowledges the specific message displayed in a visible ticket.
type PlatformTicketReadReq struct {
	g.Meta    `path:"/platform/tickets/{id}/read" method:"put" tags:"打印客服" summary:"标记客服消息已读" dc:"只将当前平台账号的已读位置推进至该工单已展示的客户消息，不改变工单状态。" permission:"l3dp:support:read"`
	ID        int64 `json:"id" in:"path" v:"required|min:1" dc:"工单主键" eg:"1"`
	MessageID int64 `json:"messageId" v:"required|min:1" dc:"本次已看到的客户消息主键" eg:"2"`
}

// PlatformTicketReadRes confirms the idempotent update.
type PlatformTicketReadRes struct{}
