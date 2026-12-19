// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// ShipmentDao is the data access object for the table plugin_l3dp_shipment.
type ShipmentDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  ShipmentColumns    // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// ShipmentColumns defines and stores column names for the table plugin_l3dp_shipment.
type ShipmentColumns struct {
	Id               string // 业务主键，自增；插入时不指定
	OrderId          string // 商业订单
	FactoryId        string // 本次寄件取件工厂；创建时从订单读取并保存
	RequestNo        string // 平台顺丰请求幂等号
	AttemptNo        string // 原运单明确取消后的合法重新叫件序号
	CarrierProduct   string // 实际接入的顺丰产品
	CarrierOrderNo   string // 顺丰受理订单号
	TrackingNo       string // 顺丰运单号，由系统获取
	SenderSnapshot   string // 工厂寄件联系人、电话、地址快照
	ReceiverSnapshot string // 客户收件地址快照
	PackageSnapshot  string // 件数、包裹参数等请求快照
	PickupStartAt    string // 预约取件开始时间
	PickupEndAt      string // 预约取件结束时间
	Status           string // created、unknown、ordered、picked_up、delivered、cancelled、failed
	HandedOverAt     string // 平台记录的工厂交件时刻
	PickedUpAt       string // 顺丰确认实际揽收时刻
	DeliveredAt      string // 顺丰确认签收时刻
	LastError        string // 叫件或轨迹异常说明
	NextActionAt     string // 宿主调度器下次查询或重试的时刻
	AttemptCount     string // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt    string // 最近一次对第三方发起操作时刻
	Version          string // 寄件并发版本
	CreatedAt        string // 创建时间，由GoFrame维护
	UpdatedAt        string // 更新时间，由GoFrame维护
	TicketId         string // 补印工单，原始发货为空
}

// shipmentColumns holds the columns for the table plugin_l3dp_shipment.
var shipmentColumns = ShipmentColumns{
	Id:               "id",
	OrderId:          "order_id",
	FactoryId:        "factory_id",
	RequestNo:        "request_no",
	AttemptNo:        "attempt_no",
	CarrierProduct:   "carrier_product",
	CarrierOrderNo:   "carrier_order_no",
	TrackingNo:       "tracking_no",
	SenderSnapshot:   "sender_snapshot",
	ReceiverSnapshot: "receiver_snapshot",
	PackageSnapshot:  "package_snapshot",
	PickupStartAt:    "pickup_start_at",
	PickupEndAt:      "pickup_end_at",
	Status:           "status",
	HandedOverAt:     "handed_over_at",
	PickedUpAt:       "picked_up_at",
	DeliveredAt:      "delivered_at",
	LastError:        "last_error",
	NextActionAt:     "next_action_at",
	AttemptCount:     "attempt_count",
	LastAttemptAt:    "last_attempt_at",
	Version:          "version",
	CreatedAt:        "created_at",
	UpdatedAt:        "updated_at",
	TicketId:         "ticket_id",
}

// NewShipmentDao creates and returns a new DAO object for table data access.
func NewShipmentDao(handlers ...gdb.ModelHandler) *ShipmentDao {
	return &ShipmentDao{
		group:    "default",
		table:    "plugin_l3dp_shipment",
		columns:  shipmentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *ShipmentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *ShipmentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *ShipmentDao) Columns() ShipmentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *ShipmentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *ShipmentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *ShipmentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
