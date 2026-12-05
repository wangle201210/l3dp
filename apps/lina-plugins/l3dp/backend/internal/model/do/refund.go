// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Refund is the golang structure of table plugin_l3dp_refund for DAO operations like Where/Data.
type Refund struct {
	g.Meta             `orm:"table:plugin_l3dp_refund, do:true"`
	Id                 any        // 业务主键，自增；插入时不指定
	OrderId            any        // 订单一笔全额退款；重试复用原记录
	PaymentId          any        // 原成功支付记录
	RefundNo           any        // 平台退款单号，重试不变
	ProviderRefundNo   any        // 经应用及商户验证的三润退款订单标识
	AmountFen          any        // 原支付全额，含已收运费和加急费
	ReasonType         any        // before_review_cancel、review_rejected
	Reason             any        // 退款原因
	Status             any        // pending、processing、unknown、success、failed
	RefundedAt         *time.Time // 本系统首次核实原单全额退款成功的时刻
	LastError          any        // 第三方错误或查询信息
	NextActionAt       *time.Time // 宿主调度器下次查询或重试的时刻
	AttemptCount       any        // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt      *time.Time // 最近一次对第三方发起操作时刻
	Version            any        // 退款并发版本
	CreatedAt          *time.Time // 创建时间，由GoFrame维护
	UpdatedAt          *time.Time // 更新时间，由GoFrame维护
	ResolutionRefundNo any        // 平台人工核对成功的支付平台退款商户单号；不替换原失败请求号，不允许跨退款复用
}
