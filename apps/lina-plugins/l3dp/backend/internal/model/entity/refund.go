// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Refund is the golang structure for table refund.
type Refund struct {
	Id                 int64      `json:"id"                 orm:"id"                   description:"业务主键，自增；插入时不指定"`
	OrderId            int64      `json:"orderId"            orm:"order_id"             description:"订单一笔全额退款；重试复用原记录"`
	PaymentId          int64      `json:"paymentId"          orm:"payment_id"           description:"原成功支付记录"`
	RefundNo           string     `json:"refundNo"           orm:"refund_no"            description:"平台退款单号，重试不变"`
	ProviderRefundNo   string     `json:"providerRefundNo"   orm:"provider_refund_no"   description:"经应用及商户验证的三润退款订单标识"`
	AmountFen          int64      `json:"amountFen"          orm:"amount_fen"           description:"原支付全额，含已收运费和加急费"`
	ReasonType         string     `json:"reasonType"         orm:"reason_type"          description:"before_review_cancel、review_rejected"`
	Reason             string     `json:"reason"             orm:"reason"               description:"退款原因"`
	Status             string     `json:"status"             orm:"status"               description:"pending、processing、unknown、success、failed"`
	RefundedAt         *time.Time `json:"refundedAt"         orm:"refunded_at"          description:"本系统首次核实原单全额退款成功的时刻"`
	LastError          string     `json:"lastError"          orm:"last_error"           description:"第三方错误或查询信息"`
	NextActionAt       *time.Time `json:"nextActionAt"       orm:"next_action_at"       description:"宿主调度器下次查询或重试的时刻"`
	AttemptCount       int        `json:"attemptCount"       orm:"attempt_count"        description:"本业务操作尝试次数；通用执行记录由宿主任务日志负责"`
	LastAttemptAt      *time.Time `json:"lastAttemptAt"      orm:"last_attempt_at"      description:"最近一次对第三方发起操作时刻"`
	Version            int        `json:"version"            orm:"version"              description:"退款并发版本"`
	CreatedAt          *time.Time `json:"createdAt"          orm:"created_at"           description:"创建时间，由GoFrame维护"`
	UpdatedAt          *time.Time `json:"updatedAt"          orm:"updated_at"           description:"更新时间，由GoFrame维护"`
	ResolutionRefundNo string     `json:"resolutionRefundNo" orm:"resolution_refund_no" description:"平台人工核对成功的支付平台退款商户单号；不替换原失败请求号，不允许跨退款复用"`
}
