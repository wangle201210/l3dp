// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// ServiceTicket is the golang structure for table service_ticket.
type ServiceTicket struct {
	Id                    int64      `json:"id"                    orm:"id"                       description:"业务主键，自增；插入时不指定"`
	TicketNo              string     `json:"ticketNo"              orm:"ticket_no"                description:"工单号"`
	CustomerId            int64      `json:"customerId"            orm:"customer_id"              description:"客户"`
	OrderId               int64      `json:"orderId"               orm:"order_id"                 description:"关联订单，普通咨询可空"`
	Kind                  string     `json:"kind"                  orm:"kind"                     description:"consultation、after_sale"`
	Title                 string     `json:"title"                 orm:"title"                    description:"问题标题"`
	Status                string     `json:"status"                orm:"status"                   description:"open、processing、resolved、closed"`
	AssignedTo            string     `json:"assignedTo"            orm:"assigned_to"              description:"受理客服的宿主用户域标识"`
	Resolution            string     `json:"resolution"            orm:"resolution"               description:"处理方案和结果，不执行退款或退货"`
	ResolvedAt            *time.Time `json:"resolvedAt"            orm:"resolved_at"              description:"解决时间"`
	ClosedAt              *time.Time `json:"closedAt"              orm:"closed_at"                description:"关闭时间"`
	CreatedAt             *time.Time `json:"createdAt"             orm:"created_at"               description:"创建时间，由GoFrame维护"`
	UpdatedAt             *time.Time `json:"updatedAt"             orm:"updated_at"               description:"更新时间，由GoFrame维护"`
	LastCustomerMessageId int64      `json:"lastCustomerMessageId" orm:"last_customer_message_id" description:"最新客户消息编号，启用前的历史消息不提示"`
	AfterSaleType         string     `json:"afterSaleType"         orm:"after_sale_type"          description:"受损件处理方式，仅补印"`
	AfterSaleState        string     `json:"afterSaleState"        orm:"after_sale_state"         description:"受损件售后进度，独立于普通沟通"`
	AfterSaleItems        string     `json:"afterSaleItems"        orm:"after_sale_items"         description:"受损件原成交明细与申请数量"`
	ApprovedBy            string     `json:"approvedBy"            orm:"approved_by"              description:"实际审核人宿主标识"`
}
