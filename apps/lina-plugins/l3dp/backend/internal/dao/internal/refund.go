// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// RefundDao is the data access object for the table plugin_l3dp_refund.
type RefundDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  RefundColumns      // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// RefundColumns defines and stores column names for the table plugin_l3dp_refund.
type RefundColumns struct {
	Id                 string // 业务主键，自增；插入时不指定
	OrderId            string // 订单一笔全额退款；重试复用原记录
	PaymentId          string // 原成功支付记录
	RefundNo           string // 平台退款单号，重试不变
	ProviderRefundNo   string // 经应用及商户验证的三润退款订单标识
	AmountFen          string // 原支付全额，含已收运费和加急费
	ReasonType         string // before_review_cancel、review_rejected
	Reason             string // 退款原因
	Status             string // pending、processing、unknown、success、failed
	RefundedAt         string // 本系统首次核实原单全额退款成功的时刻
	LastError          string // 第三方错误或查询信息
	NextActionAt       string // 宿主调度器下次查询或重试的时刻
	AttemptCount       string // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt      string // 最近一次对第三方发起操作时刻
	Version            string // 退款并发版本
	CreatedAt          string // 创建时间，由GoFrame维护
	UpdatedAt          string // 更新时间，由GoFrame维护
	ResolutionRefundNo string // 平台人工核对成功的支付平台退款商户单号；不替换原失败请求号，不允许跨退款复用
}

// refundColumns holds the columns for the table plugin_l3dp_refund.
var refundColumns = RefundColumns{
	Id:                 "id",
	OrderId:            "order_id",
	PaymentId:          "payment_id",
	RefundNo:           "refund_no",
	ProviderRefundNo:   "provider_refund_no",
	AmountFen:          "amount_fen",
	ReasonType:         "reason_type",
	Reason:             "reason",
	Status:             "status",
	RefundedAt:         "refunded_at",
	LastError:          "last_error",
	NextActionAt:       "next_action_at",
	AttemptCount:       "attempt_count",
	LastAttemptAt:      "last_attempt_at",
	Version:            "version",
	CreatedAt:          "created_at",
	UpdatedAt:          "updated_at",
	ResolutionRefundNo: "resolution_refund_no",
}

// NewRefundDao creates and returns a new DAO object for table data access.
func NewRefundDao(handlers ...gdb.ModelHandler) *RefundDao {
	return &RefundDao{
		group:    "default",
		table:    "plugin_l3dp_refund",
		columns:  refundColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *RefundDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *RefundDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *RefundDao) Columns() RefundColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *RefundDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *RefundDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *RefundDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
