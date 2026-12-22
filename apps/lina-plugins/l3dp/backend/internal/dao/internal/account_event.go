// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AccountEventDao is the data access object for the table plugin_l3dp_account_event.
type AccountEventDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  AccountEventColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// AccountEventColumns defines and stores column names for the table plugin_l3dp_account_event.
type AccountEventColumns struct {
	Id          string // 事件自增主键，最新事件编号作为客户账号变更版本
	CustomerId  string // 客户业务档案主键
	ActorId     string // 实际操作人的宿主账号标识
	Action      string // 绑定微信 bind、解绑微信 unbind、释放手机号 release
	SubjectHash string // 完整微信身份（含代次）的 SHA-256 摘要，未绑定微信时释放手机号为空串
	CreatedAt   string // 事件发生时间，绑定事件记录实际绑定时间
}

// accountEventColumns holds the columns for the table plugin_l3dp_account_event.
var accountEventColumns = AccountEventColumns{
	Id:          "id",
	CustomerId:  "customer_id",
	ActorId:     "actor_id",
	Action:      "action",
	SubjectHash: "subject_hash",
	CreatedAt:   "created_at",
}

// NewAccountEventDao creates and returns a new DAO object for table data access.
func NewAccountEventDao(handlers ...gdb.ModelHandler) *AccountEventDao {
	return &AccountEventDao{
		group:    "default",
		table:    "plugin_l3dp_account_event",
		columns:  accountEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AccountEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AccountEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AccountEventDao) Columns() AccountEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AccountEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AccountEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AccountEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
