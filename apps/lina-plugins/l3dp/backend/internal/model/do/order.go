// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Order is the golang structure of table plugin_l3dp_order for DAO operations like Where/Data.
type Order struct {
	g.Meta                  `orm:"table:plugin_l3dp_order, do:true"`
	Id                      any        // 业务主键，自增；插入时不指定
	OrderNo                 any        // 订单业务单号
	CustomerId              any        // 客户
	ShopId                  any        // 下单时分佣商户；资料停用或软删除后仍保留
	FactoryId               any        // 平台为整单选择的工厂；改派历史记入订单事件
	AssignedAt              *time.Time // 当前工厂分配时间
	ProductionStartedAt     *time.Time // 生产开始时间
	ProductionFinishedAt    *time.Time // 生产完成时间
	Status                  any        // 商业订单状态，枚举见字典与文档
	ReviewStatus            any        // pending、approved、rejected；审图通过不恢复退款资格
	ReviewedBy              any        // 审图操作人的宿主用户域标识
	ReviewedAt              *time.Time // 审图决定时间
	ReviewNote              any        // 审图意见，驳回原因必填
	ReceiverSnapshot        any        // 完整收件信息快照；不依赖后续地址簿改动
	GoodsAmountFen          any        // 商品原价，包含已选商品服务
	DiscountAmountFen       any        // 商品优惠金额；不代表需要优惠券系统
	ShippingAmountFen       any        // 客户支付运费
	RushAmountFen           any        // 加急费快照；未开通则为0
	TotalAmountFen          any        // 订单应付总额，单位分
	PaidAmountFen           any        // 历史实际收款总额，退款后不清零
	PaidGoodsAmountFen      any        // 商品实付，分佣唯一基数
	CommissionRateBps       any        // 下单时商户分佣比例快照
	CommissionAmountFen     any        // 按商品实付计算的商户佣金
	IdempotencyKey          any        // 客户本次下单幂等键
	RequestHash             any        // 下单参数摘要；相同幂等键不同请求应拒绝
	Version                 any        // 商业状态并发版本
	PaidAt                  *time.Time // 支付成功时间
	PaymentExpiresAt        *time.Time // 付款截止时刻，不固化超时分钟数
	DeliveredAt             *time.Time // 物流实际签收时间，不直接等同订单完成
	CompletedAt             *time.Time // 达到业务完成条件的时间，商户周结筛选依据
	CancelledAt             *time.Time // 未付款取消时间
	RefundedAt              *time.Time // 全额退款完成时间
	Remark                  any        // 客户备注
	CreatedAt               *time.Time // 创建时间，由GoFrame维护
	UpdatedAt               *time.Time // 更新时间，由GoFrame维护
	PricingSnapshot         any        // 下单时计价版本、所选加急及开机后处理运费的不可变计算依据
	SettlementId            any        // 已预留商户周结单；与结算明细同事务写入，金额仍以明细快照为准
	CustomerActivityVersion any        // 客户真实动作版本；独立于商业乐观锁，历史默认为0，不回填
	Painting                any        // 整单需要上色
	PaintingFileIds         any        // 本人上传的私有效果图标识数组，最多三张
	PaintingAmountFen       any        // 整单上色费（分），不参与分佣
	PaintingQuotedAt        *time.Time // 平台确认上色费时刻，作为上色订单付款期限起点
	ExpectedShipAt          *time.Time // 平台预计发货截止时间，未填写或已清空时为空
}
