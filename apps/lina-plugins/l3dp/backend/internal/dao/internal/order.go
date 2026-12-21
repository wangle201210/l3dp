// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OrderDao is the data access object for the table plugin_l3dp_order.
type OrderDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OrderColumns       // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OrderColumns defines and stores column names for the table plugin_l3dp_order.
type OrderColumns struct {
	Id                      string // 业务主键，自增；插入时不指定
	OrderNo                 string // 订单业务单号
	CustomerId              string // 客户
	ShopId                  string // 下单时分佣商户；资料停用或软删除后仍保留
	FactoryId               string // 平台为整单选择的工厂；改派历史记入订单事件
	AssignedAt              string // 当前工厂分配时间
	ProductionStartedAt     string // 生产开始时间
	ProductionFinishedAt    string // 生产完成时间
	Status                  string // 商业订单状态，枚举见字典与文档
	ReviewStatus            string // pending、approved、rejected；审图通过不恢复退款资格
	ReviewedBy              string // 审图操作人的宿主用户域标识
	ReviewedAt              string // 审图决定时间
	ReviewNote              string // 审图意见，驳回原因必填
	ReceiverSnapshot        string // 完整收件信息快照；不依赖后续地址簿改动
	GoodsAmountFen          string // 商品原价，包含已选商品服务
	DiscountAmountFen       string // 商品优惠金额；不代表需要优惠券系统
	ShippingAmountFen       string // 客户支付运费
	RushAmountFen           string // 加急费快照；未开通则为0
	TotalAmountFen          string // 订单应付总额，单位分
	PaidAmountFen           string // 历史实际收款总额，退款后不清零
	PaidGoodsAmountFen      string // 商品实付，分佣唯一基数
	CommissionRateBps       string // 下单时商户分佣比例快照
	CommissionAmountFen     string // 按商品实付计算的商户佣金
	IdempotencyKey          string // 客户本次下单幂等键
	RequestHash             string // 下单参数摘要；相同幂等键不同请求应拒绝
	Version                 string // 商业状态并发版本
	PaidAt                  string // 支付成功时间
	PaymentExpiresAt        string // 付款截止时刻，不固化超时分钟数
	DeliveredAt             string // 物流实际签收时间，不直接等同订单完成
	CompletedAt             string // 达到业务完成条件的时间，商户周结筛选依据
	CancelledAt             string // 未付款取消时间
	RefundedAt              string // 全额退款完成时间
	Remark                  string // 客户备注
	CreatedAt               string // 创建时间，由GoFrame维护
	UpdatedAt               string // 更新时间，由GoFrame维护
	PricingSnapshot         string // 下单时计价版本、所选加急及开机后处理运费的不可变计算依据
	SettlementId            string // 已预留商户周结单；与结算明细同事务写入，金额仍以明细快照为准
	CustomerActivityVersion string // 客户真实动作版本；独立于商业乐观锁，历史默认为0，不回填
	Painting                string // 整单需要上色
	PaintingFileIds         string // 本人上传的私有效果图标识数组，最多三张
	PaintingAmountFen       string // 整单上色费（分），不参与分佣
	PaintingQuotedAt        string // 平台确认上色费时刻，作为上色订单付款期限起点
	ExpectedShipAt          string // 平台预计发货截止时间，未填写或已清空时为空
}

// orderColumns holds the columns for the table plugin_l3dp_order.
var orderColumns = OrderColumns{
	Id:                      "id",
	OrderNo:                 "order_no",
	CustomerId:              "customer_id",
	ShopId:                  "shop_id",
	FactoryId:               "factory_id",
	AssignedAt:              "assigned_at",
	ProductionStartedAt:     "production_started_at",
	ProductionFinishedAt:    "production_finished_at",
	Status:                  "status",
	ReviewStatus:            "review_status",
	ReviewedBy:              "reviewed_by",
	ReviewedAt:              "reviewed_at",
	ReviewNote:              "review_note",
	ReceiverSnapshot:        "receiver_snapshot",
	GoodsAmountFen:          "goods_amount_fen",
	DiscountAmountFen:       "discount_amount_fen",
	ShippingAmountFen:       "shipping_amount_fen",
	RushAmountFen:           "rush_amount_fen",
	TotalAmountFen:          "total_amount_fen",
	PaidAmountFen:           "paid_amount_fen",
	PaidGoodsAmountFen:      "paid_goods_amount_fen",
	CommissionRateBps:       "commission_rate_bps",
	CommissionAmountFen:     "commission_amount_fen",
	IdempotencyKey:          "idempotency_key",
	RequestHash:             "request_hash",
	Version:                 "version",
	PaidAt:                  "paid_at",
	PaymentExpiresAt:        "payment_expires_at",
	DeliveredAt:             "delivered_at",
	CompletedAt:             "completed_at",
	CancelledAt:             "cancelled_at",
	RefundedAt:              "refunded_at",
	Remark:                  "remark",
	CreatedAt:               "created_at",
	UpdatedAt:               "updated_at",
	PricingSnapshot:         "pricing_snapshot",
	SettlementId:            "settlement_id",
	CustomerActivityVersion: "customer_activity_version",
	Painting:                "painting",
	PaintingFileIds:         "painting_file_ids",
	PaintingAmountFen:       "painting_amount_fen",
	PaintingQuotedAt:        "painting_quoted_at",
	ExpectedShipAt:          "expected_ship_at",
}

// NewOrderDao creates and returns a new DAO object for table data access.
func NewOrderDao(handlers ...gdb.ModelHandler) *OrderDao {
	return &OrderDao{
		group:    "default",
		table:    "plugin_l3dp_order",
		columns:  orderColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OrderDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OrderDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OrderDao) Columns() OrderColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OrderDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OrderDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *OrderDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
