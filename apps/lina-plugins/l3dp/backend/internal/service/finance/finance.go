// Package finance owns immutable merchant commission statements, never host scheduling or generic payment infrastructure.
package finance

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Statement projects a frozen weekly settlement without exposing persistence models.
type Statement struct {
	ID               int64           `json:"id" dc:"业务记录主键" eg:"1"`
	Number           string          `json:"settlementNo" dc:"不可变周结业务单号" eg:"S20261130001"`
	ShopID           int64           `json:"shopId" dc:"永久归属商户主键，0表示无商户" eg:"1"`
	PeriodStart      string          `json:"periodStart" dc:"周结开始日期，date-only YYYY-MM-DD，北京时间周一" eg:"2026-11-23"`
	PeriodEnd        string          `json:"periodEnd" dc:"周结右开结束日期，date-only YYYY-MM-DD，北京时间下一周一；不含该日" eg:"2026-11-30"`
	CutoffAt         int64           `json:"cutoffAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	OrderCount       int             `json:"orderCount" dc:"本次预留结算的订单数，含历史漏结" eg:"1"`
	PaidGoodsFen     int64           `json:"paidGoodsAmountFen" dc:"商品实付金额，分佣基数；不含运费，整数分" eg:"120"`
	CommissionFen    int64           `json:"commissionAmountFen" dc:"商品实付按快照比例计算的佣金，整数分" eg:"12"`
	Status           string          `json:"status" dc:"结算状态：generated已生成、confirmed商户已确认、paid已打款" eg:"generated"`
	Payee            json.RawMessage `json:"payee" dc:"生成结算单时商户收款资料快照" eg:"{}"`
	PaidAt           int64           `json:"paidAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	PaymentReference string          `json:"paymentReference" dc:"实际打款流水或凭证引用，未打款时为空" eg:"BANK20261130001"`
	Version          int             `json:"version" dc:"乐观锁版本；更新时须原样回传" eg:"0"`
}

// Item is one immutable order commission already reserved against duplicate settlement.
type Item struct {
	OrderID       int64  `json:"orderId" dc:"所属订单主键" eg:"1"`
	OrderNo       string `json:"orderNo" dc:"所属订单业务单号，供展示与核对" eg:"O20261130001"`
	CompletedAt   int64  `json:"completedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	PaidGoodsFen  int64  `json:"paidGoodsAmountFen" dc:"商品实付金额，分佣基数；不含运费，整数分" eg:"120"`
	RateBps       int    `json:"commissionRateBps" dc:"下单时分成比例快照，基点；1000表示10%" eg:"1000"`
	CommissionFen int64  `json:"commissionAmountFen" dc:"商品实付按快照比例计算的佣金，整数分" eg:"12"`
}

// Detail bundles a statement with its bounded item page and one scoped order-number batch.
type Detail struct {
	Statement Statement `json:"statement" dc:"可见周结单及不可变金额" eg:"{}"`
	Items     []Item    `json:"items" dc:"当前页业务明细，受接口页大小上限约束" eg:"[]"`
	Total     int       `json:"total" dc:"符合条件的总记录数" eg:"1"`
}

// Page returns a bounded settlement page.
type Page struct {
	Items []Statement `json:"items" dc:"当前页业务明细，受接口页大小上限约束" eg:"[]"`
	Total int         `json:"total" dc:"符合条件的总记录数" eg:"1"`
}

// Service separates weekly statement generation, merchant confirmation and actual payout marking.
type Service interface {
	// Generate generates one merchant's closed natural week, includes older missed orders, and returns the existing statement on replay.
	Generate(ctx context.Context, shopID int64, periodStart string) (Statement, error)
	// List returns platform-visible statements or only the current merchant's statements.
	List(ctx context.Context, page, size int, merchant bool) (Page, error)
	// Detail returns a visible statement with immutable per-order commission snapshots.
	Detail(ctx context.Context, id int64, page, size int, merchant bool) (Detail, error)
	// Confirm lets the mapped merchant acknowledge a statement without recording a payout.
	Confirm(ctx context.Context, id int64) error
	// MarkPaid requires financial authorization, an exact version and a real transaction reference.
	MarkPaid(ctx context.Context, id int64, version int, reference string) error
	// GenerateClosedWeek recovers the latest closed week for merchants with eligible orders and no current statement, including stopped or deleted shops. Persisted statements and unique order reservations prevent duplicates. This system entry needs no operator session; errors are returned for a later host tick to retry.
	GenerateClosedWeek(ctx context.Context) error
}

// serviceImpl uses one startup-owned business-access service and the fixed business timezone.
type serviceImpl struct {
	access access.Service
	zone   *time.Location
}

var _ Service = (*serviceImpl)(nil)

// New loads the agreed Shanghai timezone and rejects missing dependencies.
func New(a access.Service) (Service, error) {
	if a == nil {
		return nil, gerror.New("finance requires business access")
	}
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, gerror.Wrap(err, "load merchant settlement timezone")
	}
	return &serviceImpl{access: a, zone: zone}, nil
}
