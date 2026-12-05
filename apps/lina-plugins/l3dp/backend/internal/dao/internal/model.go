// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ModelDao is the data access object for the table plugin_l3dp_model.
type ModelDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ModelColumns       // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ModelColumns defines and stores column names for the table plugin_l3dp_model.
type ModelColumns struct {
	Id                 string // 业务主键，自增；插入时不指定
	CustomerId         string // 模型所有者
	SourceFileId       string // 官方filecap.FileID；原始模型由文件中心管理
	Sha256             string // 服务端确认的模型内容摘要
	Extension          string // 只允许stl、stp、step、obj、3mf
	ArchiveStoragePath string // 模型首次进入交易时通过官方Storage保留的原件路径；同模型多订单复用
	ArchivedAt         string // 原件归档完成时间；付款前确认归档可用
	ParseStatus        string // pending、processing、ready、failed
	ParseVersion       string // 解析器版本；重解析不改变已下单规格快照
	BaseMetrics        string // 基础几何指标，统一毫米；保留是否假定单位的标记
	PreviewFileId      string // 官方filecap.FileID；仅保存解析生成物的引用
	ParseError         string // 解析失败原因
	ParsedAt           string // 解析完成时间
	NextActionAt       string // 宿主调度器下次允许处理本模型的时刻
	AttemptCount       string // 本模型解析尝试次数，不承担通用任务日志
	LastAttemptAt      string // 最近一次解析开始时刻
	Version            string // 解析结果条件提交版本，防止过期处理者覆盖新结果
	CreatedAt          string // 创建时间，由GoFrame维护
	UpdatedAt          string // 更新时间，由GoFrame维护
	SizeBytes          string // 服务端读取原件时确认的字节数快照；新上传单文件不超过100MiB，每单不同原件合计不超过500MiB
	SourceFailureCount string // 文件执行失败次数；解析自身超时、进程信号终止或非法输出计数，平台故障不计
	SourceFilename     string // 官方文件中心原始文件名的basename快照；旧记录可为空，展示回退模型编号
}

// modelColumns holds the columns for the table plugin_l3dp_model.
var modelColumns = ModelColumns{
	Id:                 "id",
	CustomerId:         "customer_id",
	SourceFileId:       "source_file_id",
	Sha256:             "sha256",
	Extension:          "extension",
	ArchiveStoragePath: "archive_storage_path",
	ArchivedAt:         "archived_at",
	ParseStatus:        "parse_status",
	ParseVersion:       "parse_version",
	BaseMetrics:        "base_metrics",
	PreviewFileId:      "preview_file_id",
	ParseError:         "parse_error",
	ParsedAt:           "parsed_at",
	NextActionAt:       "next_action_at",
	AttemptCount:       "attempt_count",
	LastAttemptAt:      "last_attempt_at",
	Version:            "version",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
	SizeBytes:          "size_bytes",
	SourceFailureCount: "source_failure_count",
	SourceFilename:     "source_filename",
}

// NewModelDao creates and returns a new DAO object for table data access.
func NewModelDao(handlers ...gdb.ModelHandler) *ModelDao {
	return &ModelDao{
		group:    "default",
		table:    "plugin_l3dp_model",
		columns:  modelColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ModelDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ModelDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ModelDao) Columns() ModelColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ModelDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ModelDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ModelDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
