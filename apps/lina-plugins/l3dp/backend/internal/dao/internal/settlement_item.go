// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SettlementItemDao is the data access object for the table plugin_l3dp_settlement_item.
type SettlementItemDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  SettlementItemColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// SettlementItemColumns defines and stores column names for the table plugin_l3dp_settlement_item.
type SettlementItemColumns struct {
	Id                  string // 业务主键，自增；插入时不指定
	SettlementId        string // 所属商户周结单
	ShopId              string // 分佣商户，与结算单及订单必须一致
	OrderId             string // 商业订单，一笔订单只允许进入一次商户结算
	OrderCompletedAt    string // 订单完成时间快照，补结时保留原时刻
	PaidGoodsAmountFen  string // 商品实付快照
	CommissionRateBps   string // 下单分佣比例快照
	CommissionAmountFen string // 本单佣金快照
	CreatedAt           string // 创建时间，由GoFrame维护
}

// settlementItemColumns holds the columns for the table plugin_l3dp_settlement_item.
var settlementItemColumns = SettlementItemColumns{
	Id:                  "id",
	SettlementId:        "settlement_id",
	ShopId:              "shop_id",
	OrderId:             "order_id",
	OrderCompletedAt:    "order_completed_at",
	PaidGoodsAmountFen:  "paid_goods_amount_fen",
	CommissionRateBps:   "commission_rate_bps",
	CommissionAmountFen: "commission_amount_fen",
	CreatedAt:           "created_at",
}

// NewSettlementItemDao creates and returns a new DAO object for table data access.
func NewSettlementItemDao(handlers ...gdb.ModelHandler) *SettlementItemDao {
	return &SettlementItemDao{
		group:    "default",
		table:    "plugin_l3dp_settlement_item",
		columns:  settlementItemColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SettlementItemDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SettlementItemDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SettlementItemDao) Columns() SettlementItemColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SettlementItemDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SettlementItemDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SettlementItemDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
