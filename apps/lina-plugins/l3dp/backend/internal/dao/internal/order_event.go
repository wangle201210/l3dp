// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OrderEventDao is the data access object for the table plugin_l3dp_order_event.
type OrderEventDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OrderEventColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OrderEventColumns defines and stores column names for the table plugin_l3dp_order_event.
type OrderEventColumns struct {
	Id         string // 业务主键，自增；插入时不指定
	OrderId    string // 订单
	EventKey   string // 事件业务防重键，不使用自由说明充当动作类型
	EventType  string // 事件动作字典值
	FromStatus string // 事件前商业状态
	ToStatus   string // 事件后商业状态
	ActorType  string // customer、operator、system
	CustomerId string // 客户动作时的客户
	OperatorId string // 管理动作时的宿主用户域标识
	Note       string // 人可读说明
	Detail     string // 事件附加快照，不保存支付密钥
	CreatedAt  string // 创建时间，由GoFrame维护
}

// orderEventColumns holds the columns for the table plugin_l3dp_order_event.
var orderEventColumns = OrderEventColumns{
	Id:         "id",
	OrderId:    "order_id",
	EventKey:   "event_key",
	EventType:  "event_type",
	FromStatus: "from_status",
	ToStatus:   "to_status",
	ActorType:  "actor_type",
	CustomerId: "customer_id",
	OperatorId: "operator_id",
	Note:       "note",
	Detail:     "detail",
	CreatedAt:  "created_at",
}

// NewOrderEventDao creates and returns a new DAO object for table data access.
func NewOrderEventDao(handlers ...gdb.ModelHandler) *OrderEventDao {
	return &OrderEventDao{
		group:    "default",
		table:    "plugin_l3dp_order_event",
		columns:  orderEventColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OrderEventDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OrderEventDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OrderEventDao) Columns() OrderEventColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OrderEventDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OrderEventDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OrderEventDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
