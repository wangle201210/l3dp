// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Order is the golang structure for table order.
type Order struct {
	Id                      int64      `json:"id"                      orm:"id"                        description:"业务主键，自增；插入时不指定"`
	OrderNo                 string     `json:"orderNo"                 orm:"order_no"                  description:"订单业务单号"`
	CustomerId              int64      `json:"customerId"              orm:"customer_id"               description:"客户"`
	ShopId                  int64      `json:"shopId"                  orm:"shop_id"                   description:"下单时分佣商户；资料停用或软删除后仍保留"`
	FactoryId               int64      `json:"factoryId"               orm:"factory_id"                description:"平台为整单选择的工厂；改派历史记入订单事件"`
	AssignedAt              *time.Time `json:"assignedAt"              orm:"assigned_at"               description:"当前工厂分配时间"`
	ProductionStartedAt     *time.Time `json:"productionStartedAt"     orm:"production_started_at"     description:"生产开始时间"`
	ProductionFinishedAt    *time.Time `json:"productionFinishedAt"    orm:"production_finished_at"    description:"生产完成时间"`
	Status                  string     `json:"status"                  orm:"status"                    description:"商业订单状态，枚举见字典与文档"`
	ReviewStatus            string     `json:"reviewStatus"            orm:"review_status"             description:"pending、approved、rejected；审图通过不恢复退款资格"`
	ReviewedBy              string     `json:"reviewedBy"              orm:"reviewed_by"               description:"审图操作人的宿主用户域标识"`
	ReviewedAt              *time.Time `json:"reviewedAt"              orm:"reviewed_at"               description:"审图决定时间"`
	ReviewNote              string     `json:"reviewNote"              orm:"review_note"               description:"审图意见，驳回原因必填"`
	ReceiverSnapshot        string     `json:"receiverSnapshot"        orm:"receiver_snapshot"         description:"完整收件信息快照；不依赖后续地址簿改动"`
	GoodsAmountFen          int64      `json:"goodsAmountFen"          orm:"goods_amount_fen"          description:"商品原价，包含已选商品服务"`
	DiscountAmountFen       int64      `json:"discountAmountFen"       orm:"discount_amount_fen"       description:"商品优惠金额；不代表需要优惠券系统"`
	ShippingAmountFen       int64      `json:"shippingAmountFen"       orm:"shipping_amount_fen"       description:"客户支付运费"`
	RushAmountFen           int64      `json:"rushAmountFen"           orm:"rush_amount_fen"           description:"加急费快照；未开通则为0"`
	TotalAmountFen          int64      `json:"totalAmountFen"          orm:"total_amount_fen"          description:"订单应付总额，单位分"`
	PaidAmountFen           int64      `json:"paidAmountFen"           orm:"paid_amount_fen"           description:"历史实际收款总额，退款后不清零"`
	PaidGoodsAmountFen      int64      `json:"paidGoodsAmountFen"      orm:"paid_goods_amount_fen"     description:"商品实付，分佣唯一基数"`
	CommissionRateBps       int        `json:"commissionRateBps"       orm:"commission_rate_bps"       description:"下单时商户分佣比例快照"`
	CommissionAmountFen     int64      `json:"commissionAmountFen"     orm:"commission_amount_fen"     description:"按商品实付计算的商户佣金"`
	IdempotencyKey          string     `json:"idempotencyKey"          orm:"idempotency_key"           description:"客户本次下单幂等键"`
	RequestHash             string     `json:"requestHash"             orm:"request_hash"              description:"下单参数摘要；相同幂等键不同请求应拒绝"`
	Version                 int        `json:"version"                 orm:"version"                   description:"商业状态并发版本"`
	PaidAt                  *time.Time `json:"paidAt"                  orm:"paid_at"                   description:"支付成功时间"`
	PaymentExpiresAt        *time.Time `json:"paymentExpiresAt"        orm:"payment_expires_at"        description:"付款截止时刻，不固化超时分钟数"`
	DeliveredAt             *time.Time `json:"deliveredAt"             orm:"delivered_at"              description:"物流实际签收时间，不直接等同订单完成"`
	CompletedAt             *time.Time `json:"completedAt"             orm:"completed_at"              description:"达到业务完成条件的时间，商户周结筛选依据"`
	CancelledAt             *time.Time `json:"cancelledAt"             orm:"cancelled_at"              description:"未付款取消时间"`
	RefundedAt              *time.Time `json:"refundedAt"              orm:"refunded_at"               description:"全额退款完成时间"`
	Remark                  string     `json:"remark"                  orm:"remark"                    description:"客户备注"`
	CreatedAt               *time.Time `json:"createdAt"               orm:"created_at"                description:"创建时间，由GoFrame维护"`
	UpdatedAt               *time.Time `json:"updatedAt"               orm:"updated_at"                description:"更新时间，由GoFrame维护"`
	PricingSnapshot         string     `json:"pricingSnapshot"         orm:"pricing_snapshot"          description:"下单时计价版本、所选加急及开机后处理运费的不可变计算依据"`
	SettlementId            int64      `json:"settlementId"            orm:"settlement_id"             description:"已预留商户周结单；与结算明细同事务写入，金额仍以明细快照为准"`
	CustomerActivityVersion int64      `json:"customerActivityVersion" orm:"customer_activity_version" description:"客户真实动作版本；独立于商业乐观锁，历史默认为0，不回填"`
	Painting                bool       `json:"painting"                orm:"painting"                  description:"整单需要上色"`
	PaintingFileIds         string     `json:"paintingFileIds"         orm:"painting_file_ids"         description:"本人上传的私有效果图标识数组，最多三张"`
	PaintingAmountFen       int64      `json:"paintingAmountFen"       orm:"painting_amount_fen"       description:"整单上色费（分），不参与分佣"`
	PaintingQuotedAt        *time.Time `json:"paintingQuotedAt"        orm:"painting_quoted_at"        description:"平台确认上色费时刻，作为上色订单付款期限起点"`
	ExpectedShipAt          *time.Time `json:"expectedShipAt"          orm:"expected_ship_at"          description:"平台预计发货截止时间，未填写或已清空时为空"`
}
