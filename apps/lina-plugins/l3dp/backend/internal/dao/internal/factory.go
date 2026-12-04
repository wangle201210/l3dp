// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// FactoryDao is the data access object for the table plugin_l3dp_factory.
type FactoryDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  FactoryColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// FactoryColumns defines and stores column names for the table plugin_l3dp_factory.
type FactoryColumns struct {
	Id                    string // 业务主键，自增；插入时不指定
	Code                  string // 工厂业务编码，不复用
	Name                  string // 工厂名称
	ContactName           string // 取件联系人
	ContactPhone          string // 取件联系电话
	Province              string // 寄件省
	City                  string // 寄件市
	District              string // 寄件区县
	Address               string // 寄件详细地址
	Status                string // active、disabled
	Remark                string // 内部生产协调说明
	CreatedBy             string // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy             string // 最后操作的宿主用户域标识
	CreatedAt             string // 创建时间，由GoFrame维护
	UpdatedAt             string // 更新时间，由GoFrame维护
	DeletedAt             string // 资料软删除时间；不清除历史引用或释放永久绑定
	SupportedProcessCodes string // 工厂明确支持的工艺字典值；空数组不参与智能推荐
	MaxConcurrentOrders   string // 待生产与生产中订单合计上限，0表示未设置，不冒充设备产能
	Version               string // 乐观锁版本，更新时必须匹配读取版本
}

// factoryColumns holds the columns for the table plugin_l3dp_factory.
var factoryColumns = FactoryColumns{
	Id:                    "id",
	Code:                  "code",
	Name:                  "name",
	ContactName:           "contact_name",
	ContactPhone:          "contact_phone",
	Province:              "province",
	City:                  "city",
	District:              "district",
	Address:               "address",
	Status:                "status",
	Remark:                "remark",
	CreatedBy:             "created_by",
	UpdatedBy:             "updated_by",
	CreatedAt:             "created_at",
	UpdatedAt:             "updated_at",
	DeletedAt:             "deleted_at",
	SupportedProcessCodes: "supported_process_codes",
	MaxConcurrentOrders:   "max_concurrent_orders",
	Version:               "version",
}

// NewFactoryDao creates and returns a new DAO object for table data access.
func NewFactoryDao(handlers ...gdb.ModelHandler) *FactoryDao {
	return &FactoryDao{
		group:    "default",
		table:    "plugin_l3dp_factory",
		columns:  factoryColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *FactoryDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *FactoryDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *FactoryDao) Columns() FactoryColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *FactoryDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *FactoryDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *FactoryDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
