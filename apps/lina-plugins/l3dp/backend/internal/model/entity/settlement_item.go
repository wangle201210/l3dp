// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// SettlementItem is the golang structure for table settlement_item.
type SettlementItem struct {
	Id                  int64      `json:"id"                  orm:"id"                    description:"业务主键，自增；插入时不指定"`
	SettlementId        int64      `json:"settlementId"        orm:"settlement_id"         description:"所属商户周结单"`
	ShopId              int64      `json:"shopId"              orm:"shop_id"               description:"分佣商户，与结算单及订单必须一致"`
	OrderId             int64      `json:"orderId"             orm:"order_id"              description:"商业订单，一笔订单只允许进入一次商户结算"`
	OrderCompletedAt    *time.Time `json:"orderCompletedAt"    orm:"order_completed_at"    description:"订单完成时间快照，补结时保留原时刻"`
	PaidGoodsAmountFen  int64      `json:"paidGoodsAmountFen"  orm:"paid_goods_amount_fen" description:"商品实付快照"`
	CommissionRateBps   int        `json:"commissionRateBps"   orm:"commission_rate_bps"   description:"下单分佣比例快照"`
	CommissionAmountFen int64      `json:"commissionAmountFen" orm:"commission_amount_fen" description:"本单佣金快照"`
	CreatedAt           *time.Time `json:"createdAt"           orm:"created_at"            description:"创建时间，由GoFrame维护"`
}
