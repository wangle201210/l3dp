// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OrderItemDao is the data access object for the table plugin_l3dp_order_item.
type OrderItemDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OrderItemColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OrderItemColumns defines and stores column names for the table plugin_l3dp_order_item.
type OrderItemColumns struct {
	Id                string // 业务主键，自增；插入时不指定
	OrderId           string // 订单
	ModelId           string // 模型
	MaterialId        string // 材料记录
	MaterialSnapshot  string // 材料名称、工艺、颜色、图片及参数快照
	Quantity          string // 成交数量
	PrintSpec         string // 最终毫米尺寸、体积和原文件单位等成交打印规格；首期不提供缩放编辑
	EstimatedWeightG  string // 单件估重，克
	UnitAmountFen     string // 单件商品价，分
	GoodsAmountFen    string // 该明细商品总价，分
	PricingSnapshot   string // 成交价格计算快照
	CreatedAt         string // 创建时间，由GoFrame维护
	ProcessCode       string // 成交工艺字典值快照，用于工艺筛选与统计，不随材料资料修改
	AfterSaleQuantity string // 申请中或已获准的受损件数，驳回释放
}

// orderItemColumns holds the columns for the table plugin_l3dp_order_item.
var orderItemColumns = OrderItemColumns{
	Id:                "id",
	OrderId:           "order_id",
	ModelId:           "model_id",
	MaterialId:        "material_id",
	MaterialSnapshot:  "material_snapshot",
	Quantity:          "quantity",
	PrintSpec:         "print_spec",
	EstimatedWeightG:  "estimated_weight_g",
	UnitAmountFen:     "unit_amount_fen",
	GoodsAmountFen:    "goods_amount_fen",
	PricingSnapshot:   "pricing_snapshot",
	CreatedAt:         "created_at",
	ProcessCode:       "process_code",
	AfterSaleQuantity: "after_sale_quantity",
}

// NewOrderItemDao creates and returns a new DAO object for table data access.
func NewOrderItemDao(handlers ...gdb.ModelHandler) *OrderItemDao {
	return &OrderItemDao{
		group:    "default",
		table:    "plugin_l3dp_order_item",
		columns:  orderItemColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OrderItemDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OrderItemDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OrderItemDao) Columns() OrderItemColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OrderItemDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OrderItemDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OrderItemDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
