// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TicketReadDao is the data access object for the table plugin_l3dp_ticket_read.
type TicketReadDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  TicketReadColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// TicketReadColumns defines and stores column names for the table plugin_l3dp_ticket_read.
type TicketReadColumns struct {
	Id            string // 自增主键
	UserId        string // 宿主账号标识
	TicketId      string // 客服工单
	SeenMessageId string // 当前账号已看到的最新客户消息编号
	CreatedAt     string // 创建时间，由GoFrame维护
	UpdatedAt     string // 更新时间，由GoFrame维护
}

// ticketReadColumns holds the columns for the table plugin_l3dp_ticket_read.
var ticketReadColumns = TicketReadColumns{
	Id:            "id",
	UserId:        "user_id",
	TicketId:      "ticket_id",
	SeenMessageId: "seen_message_id",
	CreatedAt:     "created_at",
	UpdatedAt:     "updated_at",
}

// NewTicketReadDao creates and returns a new DAO object for table data access.
func NewTicketReadDao(handlers ...gdb.ModelHandler) *TicketReadDao {
	return &TicketReadDao{
		group:    "default",
		table:    "plugin_l3dp_ticket_read",
		columns:  ticketReadColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TicketReadDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TicketReadDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TicketReadDao) Columns() TicketReadColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TicketReadDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TicketReadDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TicketReadDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
