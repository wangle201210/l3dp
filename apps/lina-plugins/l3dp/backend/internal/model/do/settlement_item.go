// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// SettlementItem is the golang structure of table plugin_l3dp_settlement_item for DAO operations like Where/Data.
type SettlementItem struct {
	g.Meta              `orm:"table:plugin_l3dp_settlement_item, do:true"`
	Id                  any        // 业务主键，自增；插入时不指定
	SettlementId        any        // 所属商户周结单
	ShopId              any        // 分佣商户，与结算单及订单必须一致
	OrderId             any        // 商业订单，一笔订单只允许进入一次商户结算
	OrderCompletedAt    *time.Time // 订单完成时间快照，补结时保留原时刻
	PaidGoodsAmountFen  any        // 商品实付快照
	CommissionRateBps   any        // 下单分佣比例快照
	CommissionAmountFen any        // 本单佣金快照
	CreatedAt           *time.Time // 创建时间，由GoFrame维护
}
