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
	ProviderTradeNo any        // 经应用及商户验证的三润payOrderId，用于原支付与退款关联
	AmountFen       any        // 收款金额，分；组合外键保证等于订单应付总额
	Status          any        // created、waiting、unknown、success、closed、failed
	PrepayReference any        // 三润支付订单标识，不保存二维码、临时跳转地址或密钥
	LastError       any        // 最后一次错误
	NextActionAt    *time.Time // 宿主调度器下次查询或重试的时刻
	AttemptCount    any        // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt   *time.Time // 最近一次对第三方发起操作时刻
	PaidAt          *time.Time // 本系统首次核实收款成功的时刻；三润当前契约未提供渠道实际成功时刻
	ClosedAt        *time.Time // 确认关单时间
	Version         any        // 支付状态并发版本
	CreatedAt       *time.Time // 创建时间，由GoFrame维护
	UpdatedAt       *time.Time // 更新时间，由GoFrame维护
	Channel         any        // 支付方式快照；新请求仅wx_native微信扫码或ali_wap支付宝网页，旧记录只读保留
	IsSandbox       any        // 独立三润测试应用的支付标记；查询保留，不代表真实资金入账
}
