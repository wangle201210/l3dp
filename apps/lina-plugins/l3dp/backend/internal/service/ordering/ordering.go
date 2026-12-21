// Package ordering owns printing order snapshots, review decisions and the single commercial lifecycle.
package ordering

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/painting"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// View identifies an internal authorization path selected by the route, never by a client body.
type View string

const (
	Platform View = "platform"
	Customer View = "customer"
	Merchant View = "merchant"
)

// ConfirmedItem contains the exact commodity selection and amounts displayed to the customer.
type ConfirmedItem struct {
	ModelID          int64    `json:"modelId" dc:"本人模型主键" eg:"1"`
	MaterialID       int64    `json:"materialId" dc:"材料主键" eg:"1"`
	Quantity         int      `json:"quantity" dc:"打印数量，1至10000" eg:"1"`
	UnitAmountFen    int64    `json:"unitAmountFen" dc:"模型单件报价，整数分" eg:"120"`
	GoodsAmountFen   int64    `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	PostProcessCodes []string `json:"postProcessCodes" dc:"整单后处理代码，每行选择必须一致，省略为空" eg:"[\"polish\"]"`
}

// PlaceInput freezes an owned address and a server-recomputed quotation under an idempotency key.
type PlaceInput struct {
	ShippingProduct   domain.ShippingProduct `json:"shippingProduct,omitempty" v:"in:1,2" dc:"顺丰产品，2标快、1特快，省略默认标快" eg:"2"`
	Painting          bool                   `json:"painting,omitempty" dc:"是否需要整单上色，选择后等待平台确认上色费" eg:"true"`
	PaintingFileIDs   []string               `json:"paintingFileIds,omitempty" dc:"本人上色效果图标识，选填，最多3张，未选择上色时必须为空" eg:"[]"`
	QuoteDigest       string                 `json:"quoteDigest" v:"required|length:64,64" dc:"按原顺序提交服务端报价摘要，规格、服务或金额变化须重新报价" eg:"b7ff466aabbcebdd122523c9ef15668ea7387f54bfc1cc04ebe94df6a1ee7075"`
	Items             []ConfirmedItem        `json:"items" dc:"下单或成交明细，最多100项；字段金额须与重新报价一致" eg:"[]"`
	AddressID         int64                  `json:"addressId" dc:"本人收货地址簿主键" eg:"1"`
	AddressDigest     string                 `json:"addressDigest" dc:"必填，客户确认的收货地址所返回的digest，信息变化须重新确认" eg:"b7ff466aabbcebdd122523c9ef15668ea7387f54bfc1cc04ebe94df6a1ee7075"`
	GoodsAmountFen    int64                  `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	ShippingAmountFen int64                  `json:"shippingAmountFen" dc:"已确认运费，整数分；下单时与服务端重新报价一致" eg:"0"`
	RushAmountFen     int64                  `json:"rushAmountFen" dc:"已确认加急费，整数分；下单时与服务端重新报价一致" eg:"0"`
	TotalAmountFen    int64                  `json:"totalAmountFen" dc:"订单金额，含运费、加急费及已确认的上色费，整数分" eg:"120"`
	Expedited         bool                   `json:"expedited" dc:"是否选择本单加急，费用只由当前策略计算" eg:"false"`
	IdempotencyKey    string                 `json:"idempotencyKey" dc:"请求幂等键，1至64字符；相同键必须提交相同内容" eg:"checkout-001"`
	Remark            string                 `json:"remark" v:"length:0,1000" dc:"客户备注，最多1000个字符；空字符串表示未填写" eg:"请妥善包装"`
}

// Query supplies bounded commercial filters; authorization always overrides caller shop/customer scope.
type Query struct {
	Page         int
	PageSize     int
	Status       string
	Keyword      string
	ShopID       int64
	CustomerID   int64
	FactoryID    int64
	CreatedFrom  int64
	CreatedTo    int64
	ProcessCodes []string
}

// Order is a stable summary with millisecond timestamps and integer-fen values.
type Order struct {
	ExpectedShipAt          int64           `json:"expectedShipAt" dc:"预计发货截止时间，Unix timestamp in milliseconds，未设置或已发货、已终止时为0" eg:"1798297200000"`
	Painting                bool            `json:"painting" dc:"是否要求上色" eg:"true"`
	PaintingAmountFen       int64           `json:"paintingAmountFen" dc:"确认的整单上色费，整数分，未报价或无上色为0" eg:"2500"`
	PaintingImageCount      int             `json:"paintingImageCount" dc:"本人及平台可查看的效果图张数，商户始终为0" eg:"2"`
	HasUnread               *bool           `json:"hasUnread,omitempty" dc:"仅后台返回：当前账号有未阅客户动作" eg:"true"`
	CustomerActivityVersion *int64          `json:"customerActivityVersion,omitempty" dc:"仅后台返回：独立客户动作版本；标读时传实际展示的值" eg:"1"`
	ID                      int64           `json:"id" dc:"业务记录主键" eg:"1"`
	OrderNo                 string          `json:"orderNo" dc:"不可变订单业务单号" eg:"O20261130001"`
	CustomerID              int64           `json:"customerId" dc:"订单所属客户主键" eg:"1"`
	ShopID                  int64           `json:"shopId" dc:"永久归属商户主键，0表示无商户" eg:"1"`
	CustomerUsername        string          `json:"customerUsername,omitempty" dc:"平台订单列表中可见的下单账号用户名，账号缺失或不可见时省略" eg:"lin01"`
	ShopName                string          `json:"shopName" dc:"历史归属商户名称，无归属时为空" eg:"示例打印店"`
	FactoryID               int64           `json:"factoryId" dc:"当前工厂主键，0表示未分配" eg:"1"`
	FactoryName             string          `json:"factoryName" dc:"当前工厂名称，未分配时为空" eg:"示例工厂"`
	Status                  string          `json:"status" dc:"订单状态：pending_painting待上色报价、pending_payment待支付、pending_review待审、pending_production待生产、producing生产中、pending_shipment待发货、shipped已发货、completed已完成、cancelled已取消、expired已失效、refunding退款中、refunded已退款" eg:"pending_review"`
	ReviewStatus            string          `json:"reviewStatus" dc:"审图状态：pending待审核、approved通过、rejected不通过" eg:"pending"`
	ReviewNote              string          `json:"reviewNote" dc:"平台人工审图意见，未审核时为空" eg:"可制作"`
	GoodsAmountFen          int64           `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	PaidGoodsAmountFen      int64           `json:"paidGoodsAmountFen" dc:"商品实付金额，分佣基数；不含运费，整数分" eg:"120"`
	ShippingAmountFen       int64           `json:"shippingAmountFen" dc:"服务端配置的运费，整数分" eg:"0"`
	RushAmountFen           int64           `json:"rushAmountFen" dc:"下单时本单加急费，不计入商户分佣基数，整数分" eg:"0"`
	FeesSnapshot            json.RawMessage `json:"feesSnapshot" dc:"下单费用、配置版本及加急选择快照，不随配置更新" eg:"{}"`
	TotalAmountFen          int64           `json:"totalAmountFen" dc:"订单金额，含运费、加急费及已确认的上色费，整数分" eg:"120"`
	PaidAmountFen           int64           `json:"paidAmountFen" dc:"已确认实付总金额，整数分" eg:"120"`
	CommissionRateBps       int             `json:"commissionRateBps" dc:"下单时分成比例快照，基点；1000表示10%" eg:"1000"`
	CommissionAmountFen     int64           `json:"commissionAmountFen" dc:"商品实付按快照比例计算的佣金，整数分" eg:"12"`
	Receiver                json.RawMessage `json:"receiver" dc:"订单收件人快照；商户视角固定为空对象" eg:"{}"`
	Version                 int             `json:"version" dc:"乐观锁版本；更新时须原样回传" eg:"0"`
	CreatedAt               int64           `json:"createdAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	PaymentExpiresAt        int64           `json:"paymentExpiresAt" dc:"待支付或已失效订单的付款截止时间，Unix timestamp in milliseconds；其他状态为0" eg:"1796601600000"`
	PaidAt                  int64           `json:"paidAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ReviewedAt              int64           `json:"reviewedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	AssignedAt              int64           `json:"assignedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ProductionStartedAt     int64           `json:"productionStartedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	ProductionFinishedAt    int64           `json:"productionFinishedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	DeliveredAt             int64           `json:"deliveredAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	CompletedAt             int64           `json:"completedAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	Remark                  string          `json:"remark" dc:"客户备注；空字符串表示未填写" eg:"请妥善包装"`
	ItemCount               int             `json:"itemCount" dc:"成交明细行数，最多100行" eg:"2"`
	Quantity                int64           `json:"quantity" dc:"所有成交明细的打印数量合计" eg:"3"`
	EstimatedWeightG        string          `json:"estimatedWeightG" dc:"成交单件估重乘打印数量后的总估重，精确十进制克" eg:"3.600000"`
	ProcessCodes            []string        `json:"processCodes" dc:"成交工艺快照去重列表，按编码排序" eg:"[\"fdm\"]"`
	MaterialNames           []string        `json:"materialNames" dc:"成交材料名称快照去重列表，按名称排序" eg:"[\"PLA\"]"`
}

// Item is an immutable commercial line; it contains no private storage paths.
type Item struct {
	AvailableQuantity int                       `json:"availableQuantity" dc:"本人可申请售后的剩余件数，仍须在期限内提交" eg:"1"`
	ReprintAvailable  bool                      `json:"reprintAvailable" dc:"本人原件可用于补印" eg:"true"`
	ModelFilename     string                    `json:"modelFilename,omitempty" dc:"仅本人订单明细返回关联模型的原文件名，旧模型没有文件名时省略" eg:"支架.stl"`
	PostProcesses     []pricing.SelectedProcess `json:"postProcesses" dc:"成交时选中的后处理，费用见整单快照，历史按件订单保留行费用" eg:"[]"`
	ID                int64                     `json:"id" dc:"业务记录主键" eg:"1"`
	ModelID           int64                     `json:"modelId" dc:"本人模型主键" eg:"1"`
	MaterialID        int64                     `json:"materialId" dc:"材料主键" eg:"1"`
	Quantity          int                       `json:"quantity" dc:"打印数量，1至10000" eg:"1"`
	EstimatedWeightG  string                    `json:"estimatedWeightG" dc:"估算用料克重，精确十进制字符串" eg:"1.200000"`
	UnitAmountFen     int64                     `json:"unitAmountFen" dc:"模型单件报价，整数分" eg:"120"`
	GoodsAmountFen    int64                     `json:"goodsAmountFen" dc:"商品金额，整数分" eg:"120"`
	Material          json.RawMessage           `json:"material" dc:"成交时材料快照，不随材料资料变化" eg:"{}"`
	PrintSpec         json.RawMessage           `json:"printSpec" dc:"成交打印规格快照" eg:"{}"`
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
	AfterSaleDeadline int64   `json:"afterSaleDeadline,omitempty" dc:"本人订单原物流签收后72小时的申请截止时刻，Unix timestamp in milliseconds，未签收省略" eg:"1795996800000"`
	AfterSaleTicketID int64   `json:"afterSaleTicketId,omitempty" dc:"本人正在处理的受损件工单，无则省略" eg:"2"`
	JSAPIAppID        string  `json:"jsapiAppId,omitempty" dc:"仅本人待支付订单可用的付款公众号标识，未开启时省略" eg:"wx1234567890123456"`
	Order             Order   `json:"order" dc:"当前可见订单摘要" eg:"{}"`
	Items             []Item  `json:"items" dc:"下单或成交明细，最多100项；字段金额须与重新报价一致" eg:"[]"`
	Events            []Event `json:"events" dc:"最新业务事件，最多100条" eg:"[]"`
	HasReview         bool    `json:"hasReview" dc:"该可见订单是否已有客户评价；false表示尚未评价，平台隐藏评价不改变此事实" eg:"false"`
}

// Page returns one fully assembled page without requiring per-row shop/factory calls.
type Page struct {
	HasUnread     *bool         `json:"hasUnread,omitempty" dc:"仅后台返回：同角色和其它筛选条件（忽略status）是否有未阅订单" eg:"true"`
	Items         []Order       `json:"items" dc:"当前页订单摘要，最多100条" eg:"[]"`
	Total         int           `json:"total" dc:"符合条件的总记录数" eg:"1"`
	StatusCounts  []StatusCount `json:"statusCounts" dc:"相同角色及其它筛选条件下各订单状态数量，忽略当前status筛选，包含零数量状态" eg:"[]"`
	FilteredTotal int64         `json:"filteredTotal" dc:"相同角色及其它筛选条件下订单总数，忽略当前status筛选" eg:"1"`
}

// StatusCount is a scope-filtered state bucket for the current workbench, never a global platform metric.
type StatusCount struct {
	HasUnread *bool  `json:"hasUnread,omitempty" dc:"仅后台返回：该状态是否有当前账号未阅客户动作" eg:"true"`
	Status    string `json:"status" dc:"订单状态，取值见l3dp_order_status字典" eg:"pending_review"`
	Count     int64  `json:"count" dc:"该状态符合其它筛选的订单数量" eg:"1"`
}

// ExportFile is an internal bounded download projection; the controller owns binary HTTP headers, not JSON serialization.
type ExportFile struct {
	Filename    string
	ContentType string
	Bytes       []byte
}

// ModelArchive is an internal authorized storage reference, never an HTTP response DTO or physical file path.
type ModelArchive struct {
	StoragePath string
	Filename    string
	SizeBytes   int64
}

// Service serializes financial/review qualification and keeps commercial state transitions in one owner.
type Service interface {
	// Unread reports any unread order in the route-owned platform or merchant scope; customers are denied.
	Unread(context.Context, View) (bool, error)
	// MarkRead advances only the current operator account to an observed version on a visible order; future versions fail.
	MarkRead(context.Context, int64, int64, View) error
	// QuotePainting requires platform review permission and confirms one positive whole-order fee only on the current waiting version.
	QuotePainting(ctx context.Context, id int64, version int, amountFen int64) error
	// Place recomputes every confirmed line, freezes address/attribution, and converges exact request replay.
	Place(context.Context, PlaceInput) (Order, error)
	// List applies route-owned platform/customer/merchant scope before filters and pagination.
	List(context.Context, Query, View) (Page, error)
	// Export applies platform export permission and the same filters; more than 10000 visible orders are rejected before producing a CSV download.
	Export(context.Context, Query) (ExportFile, error)
	// Get returns one visible order and its persisted review-existence fact; merchant projections omit customer contact details.
	Get(context.Context, int64, View) (Detail, error)
	// ReviewModel returns an immutable model archive reference only after platform read authorization and exact order-item membership checks.
	ReviewModel(context.Context, int64, int64) (ModelArchive, error)
	// Review decides a paid unreviewed order; rejection creates its one full refund atomically.
	Review(context.Context, int64, int, bool, string) error
	// RequestRefund allows only an unreviewed paid customer's full refund, replaying an existing request safely.
	RequestRefund(context.Context, int64, string) error
	// Assign changes the current whole-order factory before production and retains history in events.
	Assign(context.Context, int64, int, int64, string) error
	// SetExpectedShipment requires platform order-write access and the current unshipped order version.
	// A future whole minute is expressed as Unix milliseconds. Zero clears the estimate. Stale writes conflict.
	SetExpectedShipment(ctx context.Context, id int64, version int, expectedShipAt int64) error
	// Progress accepts only pending_production->producing->pending_shipment operator transitions.
	Progress(context.Context, int64, int, string) error
	// Complete requires an actual recorded logistics signature before customer or platform confirmation.
	Complete(context.Context, int64, int, View) error
	// CancelUnpaid requires every external payment to be confirmed closed before marking the order cancelled.
	CancelUnpaid(context.Context, int64, View) error
}

// serviceImpl holds shared access and model pricing services; it owns no private auth or queue implementation.
type serviceImpl struct {
	access   access.Service
	models   modeling.Service
	activity orderactivity.Service
	payments payment.Service
	users    usercap.Service
	pictures painting.Service
}

var _ Service = (*serviceImpl)(nil)

// New requires the shared business services constructed at plugin startup.
func New(a access.Service, m modeling.Service, activity orderactivity.Service, payments payment.Service, users usercap.Service, pictures painting.Service) (Service, error) {
	if a == nil || m == nil || activity == nil || payments == nil || users == nil || pictures == nil {
		return nil, gerror.New("ordering requires shared access, modeling, activity, payment, user and painting services")
	}
	return &serviceImpl{access: a, models: m, activity: activity, payments: payments, users: users, pictures: pictures}, nil
}
