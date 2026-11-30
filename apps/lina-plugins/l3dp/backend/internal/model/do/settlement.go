// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Settlement is the golang structure of table plugin_l3dp_settlement for DAO operations like Where/Data.
type Settlement struct {
	g.Meta              `orm:"table:plugin_l3dp_settlement, do:true"`
	Id                  any        // 业务主键，自增；插入时不指定
	SettlementNo        any        // 结算单业务号
	ShopId              any        // 收佣商户；软删除商户也可结算历史收益
	PeriodStart         any        // 上海时区周一开始日期，含
	PeriodEnd           any        // 下一周一日期，不含
	CutoffAt            *time.Time // 上海时区period_end零点对应的UTC时刻；由结算生成服务计算并校验，不使用依赖时区规则的CHECK
	OrderCount          any        // 本次纳入订单数
	GoodsAmountFen      any        // 纳入订单商品实付合计
	CommissionAmountFen any        // 应付佣金合计
	PayeeSnapshot       any        // 生成时商户收款信息快照
	Status              any        // generated、confirmed、paid；纠纷用客服工单关联处理
	ConfirmedAt         *time.Time // 商户或平台完成核对时间
	PaidAt              *time.Time // 实际打款时间
	PaidBy              any        // 打款标记人的宿主用户域标识
	PaymentReference    any        // 实际打款流水或凭证引用
	Version             any        // 结算状态并发版本
	CreatedAt           *time.Time // 创建时间，由GoFrame维护
	UpdatedAt           *time.Time // 更新时间，由GoFrame维护
}
