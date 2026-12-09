// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OrderReadDao is the data access object for the table plugin_l3dp_order_read.
type OrderReadDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OrderReadColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OrderReadColumns defines and stores column names for the table plugin_l3dp_order_read.
type OrderReadColumns struct {
	Id          string // 业务主键，自增；插入时不指定
	UserId      string // 官方用户域标识；无宿主内部表关联
	OrderId     string // 本账号曾查看的订单主键；读取前仍校验当前订单权限
	SeenVersion string // 本人实际已展示的客户动作版本，只允许单调推进
	CreatedAt   string // 创建时间，由GoFrame维护
	UpdatedAt   string // 更新时间，由GoFrame维护
}

// orderReadColumns holds the columns for the table plugin_l3dp_order_read.
var orderReadColumns = OrderReadColumns{
	Id:          "id",
	UserId:      "user_id",
	OrderId:     "order_id",
	SeenVersion: "seen_version",
	CreatedAt:   "created_at",
	UpdatedAt:   "updated_at",
}

// NewOrderReadDao creates and returns a new DAO object for table data access.
func NewOrderReadDao(handlers ...gdb.ModelHandler) *OrderReadDao {
	return &OrderReadDao{
		group:    "default",
		table:    "plugin_l3dp_order_read",
		columns:  orderReadColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OrderReadDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OrderReadDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OrderReadDao) Columns() OrderReadColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OrderReadDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OrderReadDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OrderReadDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
