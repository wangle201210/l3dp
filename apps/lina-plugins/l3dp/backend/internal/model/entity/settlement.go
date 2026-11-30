// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Settlement is the golang structure for table settlement.
type Settlement struct {
	Id                  int64      `json:"id"                  orm:"id"                    description:"业务主键，自增；插入时不指定"`
	SettlementNo        string     `json:"settlementNo"        orm:"settlement_no"         description:"结算单业务号"`
	ShopId              int64      `json:"shopId"              orm:"shop_id"               description:"收佣商户；软删除商户也可结算历史收益"`
	PeriodStart         time.Time  `json:"periodStart"         orm:"period_start"          description:"上海时区周一开始日期，含"`
	PeriodEnd           time.Time  `json:"periodEnd"           orm:"period_end"            description:"下一周一日期，不含"`
	CutoffAt            *time.Time `json:"cutoffAt"            orm:"cutoff_at"             description:"上海时区period_end零点对应的UTC时刻；由结算生成服务计算并校验，不使用依赖时区规则的CHECK"`
	OrderCount          int        `json:"orderCount"          orm:"order_count"           description:"本次纳入订单数"`
	GoodsAmountFen      int64      `json:"goodsAmountFen"      orm:"goods_amount_fen"      description:"纳入订单商品实付合计"`
	CommissionAmountFen int64      `json:"commissionAmountFen" orm:"commission_amount_fen" description:"应付佣金合计"`
	PayeeSnapshot       string     `json:"payeeSnapshot"       orm:"payee_snapshot"        description:"生成时商户收款信息快照"`
	Status              string     `json:"status"              orm:"status"                description:"generated、confirmed、paid；纠纷用客服工单关联处理"`
	ConfirmedAt         *time.Time `json:"confirmedAt"         orm:"confirmed_at"          description:"商户或平台完成核对时间"`
	PaidAt              *time.Time `json:"paidAt"              orm:"paid_at"               description:"实际打款时间"`
	PaidBy              string     `json:"paidBy"              orm:"paid_by"               description:"打款标记人的宿主用户域标识"`
	PaymentReference    string     `json:"paymentReference"    orm:"payment_reference"     description:"实际打款流水或凭证引用"`
	Version             int        `json:"version"             orm:"version"               description:"结算状态并发版本"`
	CreatedAt           *time.Time `json:"createdAt"           orm:"created_at"            description:"创建时间，由GoFrame维护"`
	UpdatedAt           *time.Time `json:"updatedAt"           orm:"updated_at"            description:"更新时间，由GoFrame维护"`
}
