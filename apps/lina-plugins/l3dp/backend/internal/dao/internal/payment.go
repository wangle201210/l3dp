// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// PaymentDao is the data access object for the table plugin_l3dp_payment.
type PaymentDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  PaymentColumns     // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// PaymentColumns defines and stores column names for the table plugin_l3dp_payment.
type PaymentColumns struct {
	Id              string // 业务主键，自增；插入时不指定
	OrderId         string // 所属商业订单
	PaymentNo       string // 平台商户支付单号，对外部请求幂等
	ProviderTradeNo string // 经应用及商户验证的三润payOrderId，用于原支付与退款关联
	AmountFen       string // 收款金额，分；组合外键保证等于订单应付总额
	Status          string // created、waiting、unknown、success、closed、failed
	PrepayReference string // 三润支付订单标识，不保存二维码、临时跳转地址或密钥
	LastError       string // 最后一次错误
	NextActionAt    string // 宿主调度器下次查询或重试的时刻
	AttemptCount    string // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt   string // 最近一次对第三方发起操作时刻
	PaidAt          string // 本系统首次核实收款成功的时刻；三润当前契约未提供渠道实际成功时刻
	ClosedAt        string // 确认关单时间
	Version         string // 支付状态并发版本
	CreatedAt       string // 创建时间，由GoFrame维护
	UpdatedAt       string // 更新时间，由GoFrame维护
	Channel         string // 支付方式快照；新请求仅wx_native微信扫码或ali_wap支付宝网页，旧记录只读保留
	IsSandbox       string // 独立三润测试应用的支付标记；查询保留，不代表真实资金入账
}

// paymentColumns holds the columns for the table plugin_l3dp_payment.
var paymentColumns = PaymentColumns{
	Id:              "id",
	OrderId:         "order_id",
	PaymentNo:       "payment_no",
	ProviderTradeNo: "provider_trade_no",
	AmountFen:       "amount_fen",
	Status:          "status",
	PrepayReference: "prepay_reference",
	LastError:       "last_error",
	NextActionAt:    "next_action_at",
	AttemptCount:    "attempt_count",
	LastAttemptAt:   "last_attempt_at",
	PaidAt:          "paid_at",
	ClosedAt:        "closed_at",
	Version:         "version",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
	Channel:         "channel",
	IsSandbox:       "is_sandbox",
}

// NewPaymentDao creates and returns a new DAO object for table data access.
func NewPaymentDao(handlers ...gdb.ModelHandler) *PaymentDao {
	return &PaymentDao{
		group:    "default",
		table:    "plugin_l3dp_payment",
		columns:  paymentColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *PaymentDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *PaymentDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *PaymentDao) Columns() PaymentColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *PaymentDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *PaymentDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *PaymentDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
