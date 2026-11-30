// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// MaterialDao is the data access object for the table plugin_l3dp_material.
type MaterialDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  MaterialColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// MaterialColumns defines and stores column names for the table plugin_l3dp_material.
type MaterialColumns struct {
	Id              string // 业务主键，自增；插入时不指定
	Code            string // 材料业务编码，不复用
	Name            string // 材料名称
	ProcessCode     string // 打印工艺字典值，开通哪些工艺由业务配置
	Color           string // 材料颜色
	ImageFileId     string // 官方filecap.FileID；不复制图片元数据或对象存储位置
	Description     string // 材料说明
	DensityGCm3     string // 密度，克每立方厘米，按材料填写
	PricePerGramFen string // 每克价格，单位分；允许小数分
	PricingParams   string // 估重策略及参数；最终有效参数需写入报价快照
	Sort            string // 排序
	Status          string // active、disabled
	Version         string // 报价配置版本
	CreatedBy       string // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy       string // 最后操作的宿主用户域标识
	CreatedAt       string // 创建时间，由GoFrame维护
	UpdatedAt       string // 更新时间，由GoFrame维护
	DeletedAt       string // 资料软删除时间；不清除历史引用或释放永久绑定
}

// materialColumns holds the columns for the table plugin_l3dp_material.
var materialColumns = MaterialColumns{
	Id:              "id",
	Code:            "code",
	Name:            "name",
	ProcessCode:     "process_code",
	Color:           "color",
	ImageFileId:     "image_file_id",
	Description:     "description",
	DensityGCm3:     "density_g_cm3",
	PricePerGramFen: "price_per_gram_fen",
	PricingParams:   "pricing_params",
	Sort:            "sort",
	Status:          "status",
	Version:         "version",
	CreatedBy:       "created_by",
	UpdatedBy:       "updated_by",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	DeletedAt:       "deleted_at",
}

// NewMaterialDao creates and returns a new DAO object for table data access.
func NewMaterialDao(handlers ...gdb.ModelHandler) *MaterialDao {
	return &MaterialDao{
		group:    "default",
		table:    "plugin_l3dp_material",
		columns:  materialColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *MaterialDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *MaterialDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *MaterialDao) Columns() MaterialColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *MaterialDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *MaterialDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *MaterialDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
