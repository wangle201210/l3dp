// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Payment is the golang structure of table plugin_l3dp_payment for DAO operations like Where/Data.
type Payment struct {
	g.Meta          `orm:"table:plugin_l3dp_payment, do:true"`
	Id              any        // 业务主键，自增；插入时不指定
	OrderId         any        // 所属商业订单
	PaymentNo       any        // 平台商户支付单号，对外部请求幂等
	ProviderTradeNo any        // 微信交易号，确认成功后填写
	AmountFen       any        // 收款金额，分；组合外键保证等于订单应付总额
	Status          any        // created、waiting、unknown、success、closed、failed
	PrepayReference any        // 微信预支付标识，不保存客户会话密钥
	LastError       any        // 最后一次错误
	NextActionAt    *time.Time // 宿主调度器下次查询或重试的时刻
	AttemptCount    any        // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt   *time.Time // 最近一次对第三方发起操作时刻
	PaidAt          *time.Time // 第三方确认成功时间
	ClosedAt        *time.Time // 确认关单时间
	Version         any        // 支付状态并发版本
	CreatedAt       *time.Time // 创建时间，由GoFrame维护
	UpdatedAt       *time.Time // 更新时间，由GoFrame维护
	Channel         any        // 服务端支付场景快照：公众号JSAPI或微信外H5；活动原单不允许混用
}
