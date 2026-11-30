// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ShipmentEventDao is the data access object for the table plugin_l3dp_shipment_event.
type ShipmentEventDao struct {
	table    string               // table is the underlying table name of the DAO.
	group    string               // group is the database configuration group name of the current DAO.
	columns  ShipmentEventColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler   // handlers for customized model modification.
}

// ShipmentEventColumns defines and stores column names for the table plugin_l3dp_shipment_event.
type ShipmentEventColumns struct {
	Id             string // 业务主键，自增；插入时不指定
	ShipmentId     string // 寄件记录
	Source         string // 物流事件来源，首期sf
	SourceEventKey string // 第三方事件ID或稳定报文指纹
	EventType      string // accepted、picked_up、in_transit、delivered、exception等字典值
	EventAt        string // 第三方事件实际发生时间
	Description    string // 轨迹描述
	Payload        string // 必要原始数据，敏感字段脱敏
	CreatedAt      string // 创建时间，由GoFrame维护
}

// shipmentEventColumns holds the columns for the table plugin_l3dp_shipment_event.
var shipmentEventColumns = ShipmentEventColumns{
	Id:             "id",
	ShipmentId:     "shipment_id",
	Source:         "source",
	SourceEventKey: "source_event_key",
	EventType:      "event_type",
	EventAt:        "event_at",
	Description:    "description",
	Payload:        "payload",
	CreatedAt:      "created_at",
}

// NewShipmentEventDao creates and returns a new DAO object for table data access.
func NewShipmentEventDao(handlers ...gdb.ModelHandler) *ShipmentEventDao {
	return &ShipmentEventDao{
		group:    "default",
		table:    "plugin_l3dp_shipment_event",
		columns:  shipmentEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ShipmentEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ShipmentEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ShipmentEventDao) Columns() ShipmentEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ShipmentEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ShipmentEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ShipmentEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
