// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ServiceTicketDao is the data access object for the table plugin_l3dp_service_ticket.
type ServiceTicketDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  ServiceTicketColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// ServiceTicketColumns defines and stores column names for the table plugin_l3dp_service_ticket.
type ServiceTicketColumns struct {
	Id                    string // 业务主键，自增；插入时不指定
	TicketNo              string // 工单号
	CustomerId            string // 客户
	OrderId               string // 关联订单，普通咨询可空
	Kind                  string // consultation、after_sale
	Title                 string // 问题标题
	Status                string // open、processing、resolved、closed
	AssignedTo            string // 受理客服的宿主用户域标识
	Resolution            string // 处理方案和结果，不执行退款或退货
	ResolvedAt            string // 解决时间
	ClosedAt              string // 关闭时间
	CreatedAt             string // 创建时间，由GoFrame维护
	UpdatedAt             string // 更新时间，由GoFrame维护
	LastCustomerMessageId string // 最新客户消息编号，启用前的历史消息不提示
	AfterSaleType         string // 受损件处理方式，仅补印
	AfterSaleState        string // 受损件售后进度，独立于普通沟通
	AfterSaleItems        string // 受损件原成交明细与申请数量
	ApprovedBy            string // 实际审核人宿主标识
}

// serviceTicketColumns holds the columns for the table plugin_l3dp_service_ticket.
var serviceTicketColumns = ServiceTicketColumns{
	Id:                    "id",
	TicketNo:              "ticket_no",
	CustomerId:            "customer_id",
	OrderId:               "order_id",
	Kind:                  "kind",
	Title:                 "title",
	Status:                "status",
	AssignedTo:            "assigned_to",
	Resolution:            "resolution",
	ResolvedAt:            "resolved_at",
	ClosedAt:              "closed_at",
	CreatedAt:             "created_at",
	UpdatedAt:             "updated_at",
	LastCustomerMessageId: "last_customer_message_id",
	AfterSaleType:         "after_sale_type",
	AfterSaleState:        "after_sale_state",
	AfterSaleItems:        "after_sale_items",
	ApprovedBy:            "approved_by",
}

// NewServiceTicketDao creates and returns a new DAO object for table data access.
func NewServiceTicketDao(handlers ...gdb.ModelHandler) *ServiceTicketDao {
	return &ServiceTicketDao{
		group:    "default",
		table:    "plugin_l3dp_service_ticket",
		columns:  serviceTicketColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ServiceTicketDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ServiceTicketDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ServiceTicketDao) Columns() ServiceTicketColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ServiceTicketDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ServiceTicketDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ServiceTicketDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
