// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// WechatBindingDao is the data access object for the table plugin_l3dp_wechat_binding.
type WechatBindingDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  WechatBindingColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// WechatBindingColumns defines and stores column names for the table plugin_l3dp_wechat_binding.
type WechatBindingColumns struct {
	IdentityHash string // 公众号与已核验微信身份的摘要，不保存明文标识
	Generation   string // 当前绑定代次，初始无记录为零，只递增
	UpdatedAt    string // 最近一次推进代次的时间
}

// wechatBindingColumns holds the columns for the table plugin_l3dp_wechat_binding.
var wechatBindingColumns = WechatBindingColumns{
	IdentityHash: "identity_hash",
	Generation:   "generation",
	UpdatedAt:    "updated_at",
}

// NewWechatBindingDao creates and returns a new DAO object for table data access.
func NewWechatBindingDao(handlers ...gdb.ModelHandler) *WechatBindingDao {
	return &WechatBindingDao{
		group:    "default",
		table:    "plugin_l3dp_wechat_binding",
		columns:  wechatBindingColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *WechatBindingDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *WechatBindingDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *WechatBindingDao) Columns() WechatBindingColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *WechatBindingDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *WechatBindingDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *WechatBindingDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
