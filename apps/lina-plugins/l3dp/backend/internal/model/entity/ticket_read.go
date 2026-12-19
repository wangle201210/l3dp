// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// TicketRead is the golang structure for table ticket_read.
type TicketRead struct {
	Id            int64      `json:"id"            orm:"id"              description:"自增主键"`
	UserId        string     `json:"userId"        orm:"user_id"         description:"宿主账号标识"`
	TicketId      int64      `json:"ticketId"      orm:"ticket_id"       description:"客服工单"`
	SeenMessageId int64      `json:"seenMessageId" orm:"seen_message_id" description:"当前账号已看到的最新客户消息编号"`
	CreatedAt     *time.Time `json:"createdAt"     orm:"created_at"      description:"创建时间，由GoFrame维护"`
	UpdatedAt     *time.Time `json:"updatedAt"     orm:"updated_at"      description:"更新时间，由GoFrame维护"`
}
