// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ShopDao is the data access object for the table plugin_l3dp_shop.
type ShopDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ShopColumns        // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ShopColumns defines and stores column names for the table plugin_l3dp_shop.
type ShopColumns struct {
	Id                string // 业务主键，自增；插入时不指定
	Code              string // 永久商户业务编码；软删除后也不复用
	Name              string // 商户名称
	ContactName       string // 联系人
	ContactPhone      string // 联系电话
	Address           string // 门店地址
	QrcodeFileId      string // 官方filecap.FileID；二维码生成内容属于本业务，上传和存储复用文件中心
	CommissionRateBps string // 分佣万分比，1000等于10%；仅影响后续订单
	PayeeSnapshot     string // 商户结算收款信息，敏感信息应加密或掩码
	Status            string // active、disabled；停用不解除客户永久绑定
	Version           string // 资料与分佣配置乐观锁版本
	CreatedBy         string // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy         string // 最后操作的宿主用户域标识
	CreatedAt         string // 创建时间，由GoFrame维护
	UpdatedAt         string // 更新时间，由GoFrame维护
	DeletedAt         string // 资料软删除时间；不清除历史引用或释放永久绑定
}

// shopColumns holds the columns for the table plugin_l3dp_shop.
var shopColumns = ShopColumns{
	Id:                "id",
	Code:              "code",
	Name:              "name",
	ContactName:       "contact_name",
	ContactPhone:      "contact_phone",
	Address:           "address",
	QrcodeFileId:      "qrcode_file_id",
	CommissionRateBps: "commission_rate_bps",
	PayeeSnapshot:     "payee_snapshot",
	Status:            "status",
	Version:           "version",
	CreatedBy:         "created_by",
	UpdatedBy:         "updated_by",
	CreatedAt:         "created_at",
	UpdatedAt:         "updated_at",
	DeletedAt:         "deleted_at",
}

// NewShopDao creates and returns a new DAO object for table data access.
func NewShopDao(handlers ...gdb.ModelHandler) *ShopDao {
	return &ShopDao{
		group:    "default",
		table:    "plugin_l3dp_shop",
		columns:  shopColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ShopDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ShopDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ShopDao) Columns() ShopColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ShopDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ShopDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ShopDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
