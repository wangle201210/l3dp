// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OrderReviewDao is the data access object for the table plugin_l3dp_order_review.
type OrderReviewDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OrderReviewColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OrderReviewColumns defines and stores column names for the table plugin_l3dp_order_review.
type OrderReviewColumns struct {
	Id         string // 业务主键，自增；插入时不指定
	OrderId    string // 已完成订单，一单一评价
	CustomerId string // 订单所属客户
	Score      string // 评价评分，1至5
	Content    string // 评价内容
	Visibility string // visible、hidden；不通过删除抹除评价
	Reply      string // 平台回复
	RepliedBy  string // 回复人员宿主用户域标识
	RepliedAt  string // 回复时刻
	CreatedAt  string // 创建时间，由GoFrame维护
	UpdatedAt  string // 更新时间，由GoFrame维护
}

// orderReviewColumns holds the columns for the table plugin_l3dp_order_review.
var orderReviewColumns = OrderReviewColumns{
	Id:         "id",
	OrderId:    "order_id",
	CustomerId: "customer_id",
	Score:      "score",
	Content:    "content",
	Visibility: "visibility",
	Reply:      "reply",
	RepliedBy:  "replied_by",
	RepliedAt:  "replied_at",
	CreatedAt:  "created_at",
	UpdatedAt:  "updated_at",
}

// NewOrderReviewDao creates and returns a new DAO object for table data access.
func NewOrderReviewDao(handlers ...gdb.ModelHandler) *OrderReviewDao {
	return &OrderReviewDao{
		group:    "default",
		table:    "plugin_l3dp_order_review",
		columns:  orderReviewColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OrderReviewDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OrderReviewDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OrderReviewDao) Columns() OrderReviewColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OrderReviewDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OrderReviewDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OrderReviewDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
