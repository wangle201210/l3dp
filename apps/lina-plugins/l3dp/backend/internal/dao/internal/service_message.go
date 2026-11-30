// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ServiceMessageDao is the data access object for the table plugin_l3dp_service_message.
type ServiceMessageDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  ServiceMessageColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// ServiceMessageColumns defines and stores column names for the table plugin_l3dp_service_message.
type ServiceMessageColumns struct {
	Id               string // 业务主键，自增；插入时不指定
	TicketId         string // 工单
	SenderType       string // customer、operator、system
	CustomerId       string // 客户发送者
	OperatorId       string // 客服发送者宿主用户域标识
	Content          string // 消息正文
	AttachmentFileId string // 官方filecap.FileID；附件上传下载复用文件中心，另校验工单可见性
	ClientMessageKey string // 发送方稳定消息幂等键
	CreatedAt        string // 创建时间，由GoFrame维护
}

// serviceMessageColumns holds the columns for the table plugin_l3dp_service_message.
var serviceMessageColumns = ServiceMessageColumns{
	Id:               "id",
	TicketId:         "ticket_id",
	SenderType:       "sender_type",
	CustomerId:       "customer_id",
	OperatorId:       "operator_id",
	Content:          "content",
	AttachmentFileId: "attachment_file_id",
	ClientMessageKey: "client_message_key",
	CreatedAt:        "created_at",
}

// NewServiceMessageDao creates and returns a new DAO object for table data access.
func NewServiceMessageDao(handlers ...gdb.ModelHandler) *ServiceMessageDao {
	return &ServiceMessageDao{
		group:    "default",
		table:    "plugin_l3dp_service_message",
		columns:  serviceMessageColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ServiceMessageDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ServiceMessageDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ServiceMessageDao) Columns() ServiceMessageColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ServiceMessageDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ServiceMessageDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ServiceMessageDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
