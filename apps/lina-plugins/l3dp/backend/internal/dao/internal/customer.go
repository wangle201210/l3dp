// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// CustomerDao is the data access object for the table plugin_l3dp_customer.
type CustomerDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  CustomerColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// CustomerColumns defines and stores column names for the table plugin_l3dp_customer.
type CustomerColumns struct {
	Id           string // 业务主键，自增；插入时不指定
	HostUserId   string // 宿主usercap.UserID；不保存账号密码或另发会话
	ShopId       string // 首次有效扫码商户；只允许从未绑定赋值一次
	BoundAt      string // 首次绑定时间；商户停用和软删除不清空
	Remark       string // 平台业务备注，不重复维护昵称、头像、手机号或账号状态
	CreatedAt    string // 创建时间，由GoFrame维护
	UpdatedAt    string // 更新时间，由GoFrame维护
	RegisteredAt string // 微信登录后显式确认注册时间；为空时不得上传模型或下单
}

// customerColumns holds the columns for the table plugin_l3dp_customer.
var customerColumns = CustomerColumns{
	Id:           "id",
	HostUserId:   "host_user_id",
	ShopId:       "shop_id",
	BoundAt:      "bound_at",
	Remark:       "remark",
	CreatedAt:    "created_at",
	UpdatedAt:    "updated_at",
	RegisteredAt: "registered_at",
}

// NewCustomerDao creates and returns a new DAO object for table data access.
func NewCustomerDao(handlers ...gdb.ModelHandler) *CustomerDao {
	return &CustomerDao{
		group:    "default",
		table:    "plugin_l3dp_customer",
		columns:  customerColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *CustomerDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *CustomerDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *CustomerDao) Columns() CustomerColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *CustomerDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *CustomerDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *CustomerDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
