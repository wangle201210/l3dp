// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ShopUserDao is the data access object for the table plugin_l3dp_shop_user.
type ShopUserDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ShopUserColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ShopUserColumns defines and stores column names for the table plugin_l3dp_shop_user.
type ShopUserColumns struct {
	Id         string // 业务主键，自增；插入时不指定
	ShopId     string // 所属商户
	HostUserId string // usercap.UserID原值，不保存密码或复制sys_user
	Status     string // active、disabled；撤销映射用停用
	CreatedBy  string // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy  string // 最后操作的宿主用户域标识
	CreatedAt  string // 创建时间，由GoFrame维护
	UpdatedAt  string // 更新时间，由GoFrame维护
}

// shopUserColumns holds the columns for the table plugin_l3dp_shop_user.
var shopUserColumns = ShopUserColumns{
	Id:         "id",
	ShopId:     "shop_id",
	HostUserId: "host_user_id",
	Status:     "status",
	CreatedBy:  "created_by",
	UpdatedBy:  "updated_by",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
}

// NewShopUserDao creates and returns a new DAO object for table data access.
func NewShopUserDao(handlers ...gdb.ModelHandler) *ShopUserDao {
	return &ShopUserDao{
		group:    "default",
		table:    "plugin_l3dp_shop_user",
		columns:  shopUserColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ShopUserDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ShopUserDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ShopUserDao) Columns() ShopUserColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ShopUserDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ShopUserDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ShopUserDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
