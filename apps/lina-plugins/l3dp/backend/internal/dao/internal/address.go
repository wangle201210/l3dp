// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AddressDao is the data access object for the table plugin_l3dp_address.
type AddressDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AddressColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AddressColumns defines and stores column names for the table plugin_l3dp_address.
type AddressColumns struct {
	Id            string // 业务主键，自增；插入时不指定
	CustomerId    string // 所属客户
	ReceiverName  string // 收件人
	ReceiverPhone string // 收件电话
	Province      string // 省
	City          string // 市
	District      string // 区县
	Address       string // 详细地址
	IsDefault     string // 是否默认，活动地址最多一个默认项
	CreatedAt     string // 创建时间，由GoFrame维护
	UpdatedAt     string // 更新时间，由GoFrame维护
	DeletedAt     string // 资料软删除时间；不清除历史引用或释放永久绑定
}

// addressColumns holds the columns for the table plugin_l3dp_address.
var addressColumns = AddressColumns{
	Id:            "id",
	CustomerId:    "customer_id",
	ReceiverName:  "receiver_name",
	ReceiverPhone: "receiver_phone",
	Province:      "province",
	City:          "city",
	District:      "district",
	Address:       "address",
	IsDefault:     "is_default",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
	DeletedAt:     "deleted_at",
}

// NewAddressDao creates and returns a new DAO object for table data access.
func NewAddressDao(handlers ...gdb.ModelHandler) *AddressDao {
	return &AddressDao{
		group:    "default",
		table:    "plugin_l3dp_address",
		columns:  addressColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AddressDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AddressDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AddressDao) Columns() AddressColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AddressDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AddressDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *AddressDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
