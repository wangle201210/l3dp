// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SettlementDao is the data access object for the table plugin_l3dp_settlement.
type SettlementDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  SettlementColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// SettlementColumns defines and stores column names for the table plugin_l3dp_settlement.
type SettlementColumns struct {
	Id                  string // 业务主键，自增；插入时不指定
	SettlementNo        string // 结算单业务号
	ShopId              string // 收佣商户；软删除商户也可结算历史收益
	PeriodStart         string // 上海时区周一开始日期，含
	PeriodEnd           string // 下一周一日期，不含
	CutoffAt            string // 上海时区period_end零点对应的UTC时刻；由结算生成服务计算并校验，不使用依赖时区规则的CHECK
	OrderCount          string // 本次纳入订单数
	GoodsAmountFen      string // 纳入订单商品实付合计
	CommissionAmountFen string // 应付佣金合计
	PayeeSnapshot       string // 生成时商户收款信息快照
	Status              string // generated、confirmed、paid；纠纷用客服工单关联处理
	ConfirmedAt         string // 商户或平台完成核对时间
	PaidAt              string // 实际打款时间
	PaidBy              string // 打款标记人的宿主用户域标识
	PaymentReference    string // 实际打款流水或凭证引用
	Version             string // 结算状态并发版本
	CreatedAt           string // 创建时间，由GoFrame维护
	UpdatedAt           string // 更新时间，由GoFrame维护
}

// settlementColumns holds the columns for the table plugin_l3dp_settlement.
var settlementColumns = SettlementColumns{
	Id:                  "id",
	SettlementNo:        "settlement_no",
	ShopId:              "shop_id",
	PeriodStart:         "period_start",
	PeriodEnd:           "period_end",
	CutoffAt:            "cutoff_at",
	OrderCount:          "order_count",
	GoodsAmountFen:      "goods_amount_fen",
	CommissionAmountFen: "commission_amount_fen",
	PayeeSnapshot:       "payee_snapshot",
	Status:              "status",
	ConfirmedAt:         "confirmed_at",
	PaidAt:              "paid_at",
	PaidBy:              "paid_by",
	PaymentReference:    "payment_reference",
	Version:             "version",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
}

// NewSettlementDao creates and returns a new DAO object for table data access.
func NewSettlementDao(handlers ...gdb.ModelHandler) *SettlementDao {
	return &SettlementDao{
		group:    "default",
		table:    "plugin_l3dp_settlement",
		columns:  settlementColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SettlementDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SettlementDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SettlementDao) Columns() SettlementColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SettlementDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SettlementDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SettlementDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
