// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// ServiceMessage is the golang structure for table service_message.
type ServiceMessage struct {
	Id               int64      `json:"id"               orm:"id"                 description:"业务主键，自增；插入时不指定"`
	TicketId         int64      `json:"ticketId"         orm:"ticket_id"          description:"工单"`
	SenderType       string     `json:"senderType"       orm:"sender_type"        description:"customer、operator、system"`
	CustomerId       int64      `json:"customerId"       orm:"customer_id"        description:"客户发送者"`
	OperatorId       string     `json:"operatorId"       orm:"operator_id"        description:"客服发送者宿主用户域标识"`
	Content          string     `json:"content"          orm:"content"            description:"消息正文"`
	AttachmentFileId string     `json:"attachmentFileId" orm:"attachment_file_id" description:"官方filecap.FileID；附件上传下载复用文件中心，另校验工单可见性"`
	ClientMessageKey string     `json:"clientMessageKey" orm:"client_message_key" description:"发送方稳定消息幂等键"`
	CreatedAt        *time.Time `json:"createdAt"        orm:"created_at"         description:"创建时间，由GoFrame维护"`
}
