// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Payment is the golang structure for table payment.
type Payment struct {
	Id              int64      `json:"id"              orm:"id"                description:"业务主键，自增；插入时不指定"`
	OrderId         int64      `json:"orderId"         orm:"order_id"          description:"所属商业订单"`
	PaymentNo       string     `json:"paymentNo"       orm:"payment_no"        description:"平台商户支付单号，对外部请求幂等"`
	ProviderTradeNo string     `json:"providerTradeNo" orm:"provider_trade_no" description:"微信交易号，确认成功后填写"`
	AmountFen       int64      `json:"amountFen"       orm:"amount_fen"        description:"收款金额，分；组合外键保证等于订单应付总额"`
	Status          string     `json:"status"          orm:"status"            description:"created、waiting、unknown、success、closed、failed"`
	PrepayReference string     `json:"prepayReference" orm:"prepay_reference"  description:"微信预支付标识，不保存客户会话密钥"`
	LastError       string     `json:"lastError"       orm:"last_error"        description:"最后一次错误"`
	NextActionAt    *time.Time `json:"nextActionAt"    orm:"next_action_at"    description:"宿主调度器下次查询或重试的时刻"`
	AttemptCount    int        `json:"attemptCount"    orm:"attempt_count"     description:"本业务操作尝试次数；通用执行记录由宿主任务日志负责"`
	LastAttemptAt   *time.Time `json:"lastAttemptAt"   orm:"last_attempt_at"   description:"最近一次对第三方发起操作时刻"`
	PaidAt          *time.Time `json:"paidAt"          orm:"paid_at"           description:"第三方确认成功时间"`
	ClosedAt        *time.Time `json:"closedAt"        orm:"closed_at"         description:"确认关单时间"`
	Version         int        `json:"version"         orm:"version"           description:"支付状态并发版本"`
	CreatedAt       *time.Time `json:"createdAt"       orm:"created_at"        description:"创建时间，由GoFrame维护"`
	UpdatedAt       *time.Time `json:"updatedAt"       orm:"updated_at"        description:"更新时间，由GoFrame维护"`
	Channel         string     `json:"channel"         orm:"channel"           description:"服务端支付场景快照：公众号JSAPI或微信外H5；活动原单不允许混用"`
}
