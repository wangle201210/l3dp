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
	ProviderTradeNo string     `json:"providerTradeNo" orm:"provider_trade_no" description:"经应用及商户验证的三润payOrderId，用于原支付与退款关联"`
	AmountFen       int64      `json:"amountFen"       orm:"amount_fen"        description:"收款金额，分；组合外键保证等于订单应付总额"`
	Status          string     `json:"status"          orm:"status"            description:"created、waiting、unknown、success、closed、failed"`
	PrepayReference string     `json:"prepayReference" orm:"prepay_reference"  description:"三润支付订单标识，不保存二维码、临时跳转地址或密钥"`
	LastError       string     `json:"lastError"       orm:"last_error"        description:"最后一次错误"`
	NextActionAt    *time.Time `json:"nextActionAt"    orm:"next_action_at"    description:"宿主调度器下次查询或重试的时刻"`
	AttemptCount    int        `json:"attemptCount"    orm:"attempt_count"     description:"本业务操作尝试次数；通用执行记录由宿主任务日志负责"`
	LastAttemptAt   *time.Time `json:"lastAttemptAt"   orm:"last_attempt_at"   description:"最近一次对第三方发起操作时刻"`
	PaidAt          *time.Time `json:"paidAt"          orm:"paid_at"           description:"本系统首次核实收款成功的时刻；三润当前契约未提供渠道实际成功时刻"`
	ClosedAt        *time.Time `json:"closedAt"        orm:"closed_at"         description:"确认关单时间"`
	Version         int        `json:"version"         orm:"version"           description:"支付状态并发版本"`
	CreatedAt       *time.Time `json:"createdAt"       orm:"created_at"        description:"创建时间，由GoFrame维护"`
	UpdatedAt       *time.Time `json:"updatedAt"       orm:"updated_at"        description:"更新时间，由GoFrame维护"`
	Channel         string     `json:"channel"         orm:"channel"           description:"支付方式快照；新请求仅wx_native微信扫码或ali_wap支付宝网页，旧记录只读保留"`
	IsSandbox       bool       `json:"isSandbox"       orm:"is_sandbox"        description:"独立三润测试应用的支付标记；查询保留，不代表真实资金入账"`
}
