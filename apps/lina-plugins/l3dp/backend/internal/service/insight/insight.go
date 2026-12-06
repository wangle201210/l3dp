// Package insight projects bounded operating facts from existing orders, receipts, refunds and settlements.
package insight

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"lina-plugin-l3dp/backend/internal/service/access"
)

// Metrics uses event-time amounts; historical successful receipts are not rewritten by later refunds.
type Metrics struct {
	OrderCount    int64 `json:"orderCount" dc:"期间创建的订单数量，包含尚未付款订单" eg:"12"`
	ReceivedFen   int64 `json:"receivedAmountFen" dc:"期间成功支付流水金额，整数分；包含运费，不扣退款" eg:"15000"`
	RefundedFen   int64 `json:"refundedAmountFen" dc:"期间成功退款流水金额，整数分，按退款成功时刻统计" eg:"1000"`
	PaidGoodsFen  int64 `json:"paidGoodsAmountFen" dc:"期间成功收款订单的商品实付快照累计，整数分；不扣历史退款" eg:"14000"`
	CommissionFen int64 `json:"commissionAmountFen" dc:"期间成功收款订单佣金快照累计，整数分；不等同已结算收益或利润" eg:"1400"`
}

// Day is one Shanghai calendar-day bucket, including zero-activity dates.
type Day struct {
	Date string `json:"date" dc:"北京时间自然日，date-only YYYY-MM-DD" eg:"2026-12-01"`
	Metrics
}

// Pending is a current-state work queue; payout counts statements, other fields count orders.
type Pending struct {
	Review     int64 `json:"review" dc:"待审核订单数" eg:"2"`
	Production int64 `json:"production" dc:"待生产订单数" eg:"3"`
	Producing  int64 `json:"producing" dc:"生产中订单数" eg:"2"`
	Shipment   int64 `json:"shipment" dc:"待发货订单数" eg:"1"`
	Completion int64 `json:"completion" dc:"已发货但尚未确认完成订单数；包含运输中订单" eg:"1"`
	Payout     int64 `json:"payout" dc:"已生成或已确认且尚未打款的周结单数" eg:"1"`
	PayoutFen  int64 `json:"payoutAmountFen" dc:"待打款周结单佣金合计，整数分" eg:"1200"`
}

// RecentOrder carries no receiver contact, private file, payment credential or internal remark.
type RecentOrder struct {
	ID        int64  `json:"id" dc:"订单业务主键" eg:"1"`
	Number    string `json:"orderNo" dc:"订单业务单号" eg:"O20261201001"`
	Status    string `json:"status" dc:"订单状态，使用l3dp_order_status字典" eg:"pending_review"`
	TotalFen  int64  `json:"totalAmountFen" dc:"订单应付金额，整数分" eg:"1000"`
	CreatedAt int64  `json:"createdAt" dc:"创建时间，Unix timestamp in milliseconds" eg:"1796040000000"`
}

// ProcessShare counts recently created order lines using their immutable material snapshot.
type ProcessShare struct {
	Code      string `json:"code" dc:"成交材料工艺字典值；空字符串表示未指定" eg:"FDM"`
	ItemCount int64  `json:"itemCount" dc:"对应订单明细行数，不是订单数；最多20种工艺" eg:"10"`
	Quantity  int64  `json:"quantity" dc:"该工艺打印件数量合计" eg:"20"`
}

// Snapshot is a fixed-size, safe operating projection shared by platform and exact-shop views.
type Snapshot struct {
	GeneratedAt       int64          `json:"generatedAt" dc:"统计读取开始时刻，Unix timestamp in milliseconds；非跨查询原子快照" eg:"1796040000000"`
	TimeZone          string         `json:"timeZone" dc:"自然日统计时区，固定Asia/Shanghai" eg:"Asia/Shanghai"`
	Today             Metrics        `json:"today" dc:"北京时间今日零时至统计读取时刻的事实" eg:"{}"`
	Last7Days         Metrics        `json:"last7Days" dc:"含今日的最近7个北京时间自然日，至统计读取时刻" eg:"{}"`
	Daily             []Day          `json:"daily" dc:"由早到晚固定7个自然日，缺失日期补0" eg:"[]"`
	Pending           Pending        `json:"pending" dc:"当前业务待办，不受7日窗口限制" eg:"{}"`
	RecentOrders      []RecentOrder  `json:"recentOrders" dc:"最新8个订单，按创建时间和主键倒序" eg:"[]"`
	Processes         []ProcessShare `json:"processes" dc:"近7日付款成交订单（不含退款中及已退款）明细按工艺快照分组，最多20种；未付款、已取消订单不计入" eg:"[]"`
	OtherProcessItems int64          `json:"otherProcessItems" dc:"超过前20种工艺的明细行数，供饼图其他分组" eg:"0"`
}

// PlatformDashboard is the separately authorized platform operating projection.
type PlatformDashboard struct{ Snapshot }

// ShopDashboard is confined to the current session's explicit shop mapping.
type ShopDashboard struct {
	ShopID int64 `json:"shopId" dc:"当前会话映射的商户，不接受客户端指定" eg:"1"`
	Snapshot
}

// Service exposes only fixed seven-day operating views; callers cannot choose another shop or unbounded windows.
type Service interface {
	// Platform requires l3dp:dashboard:read and whole-platform scope before all aggregate queries.
	Platform(context.Context) (PlatformDashboard, error)
	// Shop requires the current active mapping; every count, sum and recent row is SQL-filtered by that shop.
	Shop(context.Context) (ShopDashboard, error)
}

type serviceImpl struct {
	access access.Service
	zone   *time.Location
}

var _ Service = (*serviceImpl)(nil)

// New receives the startup-owned identity boundary and loads the agreed business timezone.
func New(a access.Service) (Service, error) {
	if a == nil {
		return nil, gerror.New("insight requires business access")
	}
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return nil, gerror.Wrap(err, "load insight timezone")
	}
	return &serviceImpl{access: a, zone: zone}, nil
}
