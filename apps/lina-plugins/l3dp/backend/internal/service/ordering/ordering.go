// Package ordering owns printing order snapshots, review decisions and the single commercial lifecycle.
package ordering

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// View identifies an internal authorization path selected by the route, never by a client body.
type View string

const (
	Platform View = "platform"
	Customer View = "customer"
	Merchant View = "merchant"
)

// Config contains deployment-owned order charges and timeout policy, never client-provided money.
type Config struct {
	ShippingAmountFen int64
	PaymentTTL        time.Duration
}

// ConfirmedItem contains the exact commodity selection and amounts displayed to the customer.
type ConfirmedItem struct {
	ModelID        int64 `json:"modelId" dc:"本人模型主键" eg:"1"`
	MaterialID     int64 `json:"materialId" dc:"材料主键" eg:"1"`
	Quantity       int   `json:"quantity" dc:"打印数量，1至10000" eg:"1"`
	UnitAmountFen  int64 `json:"unitAmountFen" dc:"模型单件报价，整数分" eg:"120"`
	GoodsAmountFen int64 `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
}

// PlaceInput freezes an owned address and a server-recomputed quotation under an idempotency key.
type PlaceInput struct {
	Items          []ConfirmedItem `json:"items" dc:"下单或成交明细，最多100项；字段金额须与重新报价一致" eg:"[]"`
	AddressID      int64           `json:"addressId" dc:"本人收货地址簿主键" eg:"1"`
	GoodsAmountFen int64           `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	TotalAmountFen int64           `json:"totalAmountFen" dc:"应付总金额，商品金额加服务端运费，整数分" eg:"120"`
	IdempotencyKey string          `json:"idempotencyKey" dc:"请求幂等键，1至64字符；相同键必须提交相同内容" eg:"checkout-001"`
	Remark         string          `json:"remark" dc:"客户备注；空字符串表示未填写" eg:"请妥善包装"`
}

// Query supplies bounded commercial filters; authorization always overrides caller shop/customer scope.
type Query struct {
	Page     int
	PageSize int
	Status   string
	Keyword  string
	ShopID   int64
}

// Order is a stable summary with millisecond timestamps and integer-fen values.
type Order struct {
	ID                   int64           `json:"id" dc:"业务记录主键" eg:"1"`
	OrderNo              string          `json:"orderNo" dc:"不可变订单业务单号" eg:"O20261130001"`
	CustomerID           int64           `json:"customerId" dc:"订单所属客户主键" eg:"1"`
	ShopID               int64           `json:"shopId" dc:"永久归属商户主键，0表示无商户" eg:"1"`
	ShopName             string          `json:"shopName" dc:"历史归属商户名称，无归属时为空" eg:"示例打印店"`
	FactoryID            int64           `json:"factoryId" dc:"当前工厂主键，0表示未分配" eg:"1"`
	FactoryName          string          `json:"factoryName" dc:"当前工厂名称，未分配时为空" eg:"示例工厂"`
	Status               string          `json:"status" dc:"订单状态：pending_payment待支付、pending_review待审、pending_production待生产、producing生产中、pending_shipment待发货、shipped已发货、completed已完成、cancelled已取消、refunding退款中、refunded已退款" eg:"pending_review"`
	ReviewStatus         string          `json:"reviewStatus" dc:"审图状态：pending待审核、approved通过、rejected不通过" eg:"pending"`
	ReviewNote           string          `json:"reviewNote" dc:"平台人工审图意见，未审核时为空" eg:"可制作"`
	GoodsAmountFen       int64           `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	PaidGoodsAmountFen   int64           `json:"paidGoodsAmountFen" dc:"商品实付金额，分佣基数；不含运费，整数分" eg:"120"`
	ShippingAmountFen    int64           `json:"shippingAmountFen" dc:"服务端配置的运费，整数分" eg:"0"`
	TotalAmountFen       int64           `json:"totalAmountFen" dc:"应付总金额，商品金额加服务端运费，整数分" eg:"120"`
	PaidAmountFen        int64           `json:"paidAmountFen" dc:"已确认实付总金额，整数分" eg:"120"`
	CommissionRateBps    int             `json:"commissionRateBps" dc:"下单时分成比例快照，基点；1000表示10%" eg:"1000"`
	CommissionAmountFen  int64           `json:"commissionAmountFen" dc:"商品实付按快照比例计算的佣金，整数分" eg:"12"`
	Receiver             json.RawMessage `json:"receiver" dc:"订单收件人快照；商户视角固定为空对象" eg:"{}"`
	Version              int             `json:"version" dc:"乐观锁版本；更新时须原样回传" eg:"0"`
	CreatedAt            int64           `json:"createdAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	PaidAt               int64           `json:"paidAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ReviewedAt           int64           `json:"reviewedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	AssignedAt           int64           `json:"assignedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ProductionStartedAt  int64           `json:"productionStartedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ProductionFinishedAt int64           `json:"productionFinishedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	DeliveredAt          int64           `json:"deliveredAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	CompletedAt          int64           `json:"completedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	Remark               string          `json:"remark" dc:"客户备注；空字符串表示未填写" eg:"请妥善包装"`
}

// Item is an immutable commercial line; it contains no private storage paths.
type Item struct {
	ID               int64           `json:"id" dc:"业务记录主键" eg:"1"`
	ModelID          int64           `json:"modelId" dc:"本人模型主键" eg:"1"`
	MaterialID       int64           `json:"materialId" dc:"材料主键" eg:"1"`
	Quantity         int             `json:"quantity" dc:"打印数量，1至10000" eg:"1"`
	EstimatedWeightG string          `json:"estimatedWeightG" dc:"估算用料克重，精确十进制字符串" eg:"1.200000"`
	UnitAmountFen    int64           `json:"unitAmountFen" dc:"模型单件报价，整数分" eg:"120"`
	GoodsAmountFen   int64           `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	Material         json.RawMessage `json:"material" dc:"成交时材料快照，不随材料资料变化" eg:"{}"`
	PrintSpec        json.RawMessage `json:"printSpec" dc:"成交打印规格快照" eg:"{}"`
}

// Event records business transitions independently of generic host access logging.
type Event struct {
	Type       string `json:"type" dc:"业务事件类型，见l3dp_order_event字典" eg:"review_approved"`
	FromStatus string `json:"fromStatus" dc:"状态变化前状态，首次事件为空" eg:"pending_review"`
	ToStatus   string `json:"toStatus" dc:"状态变化后状态" eg:"pending_production"`
	Note       string `json:"note" dc:"业务事件说明，空字符串表示无附加说明" eg:"审核通过"`
	CreatedAt  int64  `json:"createdAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
}

// Detail bundles one visible order with immutable lines and a bounded event timeline.
type Detail struct {
	Order  Order   `json:"order" dc:"当前可见订单摘要" eg:"{}"`
	Items  []Item  `json:"items" dc:"下单或成交明细，最多100项；字段金额须与重新报价一致" eg:"[]"`
	Events []Event `json:"events" dc:"最新业务事件，最多100条" eg:"[]"`
}

// Page returns one fully assembled page without requiring per-row shop/factory calls.
type Page struct {
	Items []Order `json:"items" dc:"当前页订单摘要，最多100条" eg:"[]"`
	Total int     `json:"total" dc:"符合条件的总记录数" eg:"1"`
}

// ModelArchive is an internal authorized storage reference, never an HTTP response DTO or physical file path.
type ModelArchive struct {
	StoragePath string
	Filename    string
	SizeBytes   int64
}

// Service serializes financial/review qualification and keeps commercial state transitions in one owner.
type Service interface {
	// Place recomputes every confirmed line, freezes address/attribution, and converges exact request replay.
	Place(context.Context, PlaceInput) (Order, error)
	// List applies route-owned platform/customer/merchant scope before filters and pagination.
	List(context.Context, Query, View) (Page, error)
	// Get returns only a visible order; merchant projections omit customer contact details.
	Get(context.Context, int64, View) (Detail, error)
	// ReviewModel returns an immutable model archive reference only after platform read authorization and exact order-item membership checks.
	ReviewModel(context.Context, int64, int64) (ModelArchive, error)
	// Review decides a paid unreviewed order; rejection creates its one full refund atomically.
	Review(context.Context, int64, int, bool, string) error
	// RequestRefund allows only an unreviewed paid customer's full refund, replaying an existing request safely.
	RequestRefund(context.Context, int64, string) error
	// Assign changes the current whole-order factory before production and retains history in events.
	Assign(context.Context, int64, int, int64, string) error
	// Progress accepts only pending_production->producing->pending_shipment operator transitions.
	Progress(context.Context, int64, int, string) error
	// Complete requires an actual recorded logistics signature before customer or platform confirmation.
	Complete(context.Context, int64, int, View) error
	// CancelUnpaid requires every external payment to be confirmed closed before marking the order cancelled.
	CancelUnpaid(context.Context, int64, View) error
}

// serviceImpl holds shared access and model pricing services; it owns no private auth or queue implementation.
type serviceImpl struct {
	access access.Service
	models modeling.Service
	config Config
}

var _ Service = (*serviceImpl)(nil)

// New validates monetary configuration and requires the already-constructed model/access services.
func New(a access.Service, m modeling.Service, c Config) (Service, error) {
	if a == nil || m == nil {
		return nil, gerror.New("ordering requires shared access and modeling services")
	}
	if c.ShippingAmountFen < 0 || c.PaymentTTL < 0 {
		return nil, gerror.New("invalid order charges or timeout")
	}
	return &serviceImpl{access: a, models: m, config: c}, nil
}
