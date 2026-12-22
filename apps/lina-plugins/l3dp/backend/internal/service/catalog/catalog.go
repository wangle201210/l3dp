// Package catalog manages business master data while reusing host users, files and permissions.
package catalog

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Page is a bounded, fully assembled result, requiring no per-row follow-up queries.
type Page[T any] struct {
	Items []T `json:"items" dc:"当前页业务记录；无记录时为空数组" eg:"[]"`
	Total int `json:"total" dc:"符合筛选和权限范围的总记录数" eg:"1"`
}

// Query supplies bounded filtering without accepting arbitrary SQL column names.
type Query struct {
	Page     int
	PageSize int
	Keyword  string
	Status   string
}

// Service owns shops, factories, materials, immutable attribution and customer address books.
type Service interface {
	// Shops lists platform-visible shops with bounded filtering.
	Shops(context.Context, Query) (Page[Shop], error)
	// SaveShop creates or updates one visible shop, checking version and preserving its stable code.
	SaveShop(context.Context, int64, ShopInput) (int64, error)
	// DeleteShop requires all memberships to be disabled and preserves customer attribution.
	DeleteShop(context.Context, int64) error
	// MyShop returns only the actor's mapped shop, including a stopped historical business record.
	MyShop(context.Context) (Shop, error)
	// SetMember requires a visible host user for grants. Deleted shops and accounts allow exact revocation only.
	SetMember(context.Context, int64, MemberInput) error
	// Members returns a bounded shop-member page after platform authorization.
	Members(context.Context, int64, Query) (Page[Member], error)
	// Factories lists platform-visible factory master records.
	Factories(context.Context, Query) (Page[Factory], error)
	// SuggestFactories returns at most twenty compatible active factories for an approved, pending-production order.
	// It checks both order-read and factory-read access, derives immutable process requirements and never changes assignments.
	SuggestFactories(context.Context, int64) (FactorySuggestions, error)
	// SaveFactory changes platform-visible factory data only when the submitted version matches; stale edits conflict.
	SaveFactory(context.Context, int64, FactoryInput) (int64, error)
	// DeleteFactory soft-deletes a factory while historical orders retain their references.
	DeleteFactory(context.Context, int64) error
	// Materials returns active customer-visible materials or platform master data.
	Materials(context.Context, Query, bool) (Page[Material], error)
	// SaveMaterial validates exact decimals and parameters before changing future pricing.
	SaveMaterial(context.Context, int64, MaterialInput) (int64, error)
	// DeleteMaterial hides a material without mutating existing order snapshots.
	DeleteMaterial(context.Context, int64) error
	// Customers lists platform customer attribution without exposing host authentication storage.
	Customers(context.Context, Query) (Page[Customer], error)
	// BindShop binds an unregistered customer's first active shop or reports an invalid code.
	// Already attributed customers keep their shop. Registered direct customers keep zero shop and binding time.
	BindShop(context.Context, string) (PublicCustomer, error)
	// Registration reads confirmation and attribution without creating a customer or changing the first scanned shop.
	Registration(context.Context) (Registration, error)
	// RegisterCustomer explicitly confirms the current host user's printing registration once; it does not create another account, collect a phone or assign a management role.
	RegisterCustomer(context.Context) (Registration, error)
	// Addresses lists the authenticated customer's address book.
	Addresses(context.Context) ([]Address, error)
	// SaveAddress creates/updates only an owned address; default changes serialize on the customer.
	SaveAddress(context.Context, int64, AddressInput) (int64, error)
	// DeleteAddress soft-deletes one owned address without changing any order snapshot.
	DeleteAddress(context.Context, int64) error
}

// serviceImpl shares official user/file capabilities and the plugin access boundary.
type serviceImpl struct {
	access access.Service
	users  usercap.Service
	files  filecap.Service
}

var _ Service = (*serviceImpl)(nil)

// New accepts startup-owned dependencies explicitly and fails if a required capability is missing.
func New(a access.Service, u usercap.Service, f filecap.Service) (Service, error) {
	if a == nil || u == nil || f == nil {
		return nil, gerror.New("printing catalog requires access, host users and files")
	}
	return &serviceImpl{access: a, users: u, files: f}, nil
}

// ShopInput is the business configuration used for both a new shop and a versioned update.
type ShopInput struct {
	Code              string          `json:"code" dc:"商户业务编码，1至32位ASCII字母、数字、下划线或连字符；创建后不可修改或复用" eg:"SHOP001"`
	Name              string          `json:"name" dc:"商户名称" eg:"速立印大学城店"`
	ContactName       string          `json:"contactName" dc:"门店联系人；未填写时为空字符串" eg:"张先生"`
	ContactPhone      string          `json:"contactPhone" dc:"门店联系电话；未填写时为空字符串" eg:"13800000000"`
	Address           string          `json:"address" dc:"门店地址；未填写时为空字符串" eg:"成都市武侯区学府路1号"`
	CommissionRateBps int             `json:"commissionRateBps" dc:"新订单分佣比例，整数万分比0到10000。新增省略时默认1000（10%），更新必填，0表示不分佣" eg:"1000"`
	Payee             json.RawMessage `json:"payee" dc:"商户收款信息JSON对象，供平台打款使用；未配置时为空对象" eg:"{}"`
	Status            string          `json:"status" dc:"商户状态：active启用、disabled停用；停用不解除客户永久归属" eg:"active"`
	Version           int             `json:"version" dc:"乐观锁版本；新增时为0，更新时提交上次读取的版本" eg:"0"`
}

// Shop is a stable business projection; host timestamps never leak as time.Time JSON.
type Shop struct {
	ID int64 `json:"id" dc:"商户业务主键" eg:"1"`
	ShopInput
	QrcodeFileID string `json:"qrcodeFileId" dc:"接单码生成接口维护的文件标识；空字符串表示尚未生成" eg:"123"`
	CreatedAt    int64  `json:"createdAt" dc:"创建时间，Unix timestamp in milliseconds" eg:"1796006400000"`
	UpdatedAt    int64  `json:"updatedAt" dc:"更新时间，Unix timestamp in milliseconds" eg:"1796006400000"`
}

// FactoryInput stores contact and pickup address details, without introducing a factory login subsystem.
type FactoryInput struct {
	Code                  string   `json:"code" dc:"工厂业务编码，最多32字符；创建后不可修改或复用" eg:"FACTORY001"`
	Name                  string   `json:"name" dc:"工厂名称" eg:"成都3D打印工厂"`
	ContactName           string   `json:"contactName" dc:"快递取件联系人，最多64字符且不超过100字节" eg:"李先生"`
	ContactPhone          string   `json:"contactPhone" dc:"快递取件联系电话，最多20字节" eg:"13800000001"`
	Province              string   `json:"province" dc:"取件地址所在省，必填" eg:"四川省"`
	City                  string   `json:"city" dc:"取件地址所在市，必填" eg:"成都市"`
	District              string   `json:"district" dc:"取件地址所在区县；未填写时为空字符串" eg:"武侯区"`
	Address               string   `json:"address" dc:"详细取件地址，最多200字节" eg:"科华路1号"`
	Status                string   `json:"status" dc:"工厂状态：active启用、disabled停用" eg:"active"`
	Remark                string   `json:"remark" dc:"平台协调工厂的业务备注；未填写时为空字符串" eg:"取件前电话联系"`
	SupportedProcessCodes []string `json:"supportedProcessCodes" dc:"明确支持的工艺字典值，最多50种；空数组不参与推荐" eg:"[\"FDM\"]"`
	MaxConcurrentOrders   int      `json:"maxConcurrentOrders" dc:"待生产与生产中订单合计上限，0表示不设上限，最大10000；不代表设备额定产能" eg:"0"`
	Version               int      `json:"version" v:"min:0" dc:"乐观锁版本；新增时为0，更新时提交上次读取的版本，过期返回冲突" eg:"0"`
}

// Factory projects editable master data and numeric timestamps.
type Factory struct {
	ID int64 `json:"id" dc:"工厂业务主键" eg:"1"`
	FactoryInput
	CreatedAt              int64 `json:"createdAt" dc:"创建时间，Unix timestamp in milliseconds" eg:"1796006400000"`
	UpdatedAt              int64 `json:"updatedAt" dc:"更新时间，Unix timestamp in milliseconds" eg:"1796006400000"`
	PendingProductionCount int64 `json:"pendingProductionCount" dc:"当前分配给本工厂的待生产订单数，不表示额定产能" eg:"2"`
	ProducingCount         int64 `json:"producingCount" dc:"当前分配给本工厂的生产中订单数" eg:"1"`
	PendingShipmentCount   int64 `json:"pendingShipmentCount" dc:"当前分配给本工厂的待发货订单数" eg:"1"`
}

// SuggestionReason explains why no automatic candidate ranking is available.
type SuggestionReason string

const (
	SuggestionUnknownProcess   SuggestionReason = "unknown_process"
	SuggestionTooManyFactories SuggestionReason = "too_many_factories"
	SuggestionNoMatch          SuggestionReason = "no_match"
)

// FactoryCandidate exposes current load and exact city matching without claiming physical distance or utilization.
type FactoryCandidate struct {
	Factory    Factory `json:"factory" dc:"可见且覆盖订单全部工艺的启用工厂及当前负载" eg:"{}"`
	SameCity   bool    `json:"sameCity" dc:"是否与订单收件城市精确匹配；城市缺失时为false，不计算地理距离" eg:"true"`
	QueueCount int64   `json:"queueCount" dc:"当前待生产与生产中订单数合计" eg:"2"`
}

// FactorySuggestions is advisory; a human still confirms through the existing assign-factory operation.
type FactorySuggestions struct {
	OrderID              int64              `json:"orderId" dc:"已审核且待生产订单主键" eg:"1"`
	RequiredProcessCodes []string           `json:"requiredProcessCodes" dc:"从成交明细快照去重得到的工艺要求" eg:"[\"FDM\"]"`
	Reason               SuggestionReason   `json:"reason" dc:"无推荐原因：unknown_process明细工艺未知、too_many_factories启用工厂超过500需人工搜索、no_match无匹配或剩余队列空间；有候选时为空" eg:""`
	Candidates           []FactoryCandidate `json:"candidates" dc:"最多20项，按同收件城市优先、队列少优先、主键升序排序" eg:"[]"`
}

// PricingParams defines the material-owned weight factor as an exact decimal, not a floating-point multiplier.
type PricingParams struct {
	WeightFactor string `json:"weightFactor" dc:"正十进制估重系数字符串；省略时按1计算" eg:"1"`
}

// MaterialInput separates exact decimal strings from integer money totals and version control.
type MaterialInput struct {
	Code            string        `json:"code" dc:"材料业务编码，最多32字符；创建后不可修改或复用" eg:"PLA001"`
	Name            string        `json:"name" dc:"材料名称" eg:"PLA"`
	ProcessCode     string        `json:"processCode" dc:"官方l3dp_print_process字典的打印工艺值；未指定时为空字符串" eg:""`
	Color           string        `json:"color" dc:"材料颜色；未指定时为空字符串" eg:"白色"`
	ImageFileID     string        `json:"imageFileId" dc:"官方文件中心的材料图片标识；空字符串表示未配置" eg:""`
	Description     string        `json:"description" dc:"材料说明；未填写时为空字符串" eg:"适合常规模型打印"`
	Density         string        `json:"densityGCm3" dc:"密度，单位克每立方厘米；正十进制字符串，最多8位整数和6位小数，不自动舍入" eg:"1.240000"`
	PricePerGramFen string        `json:"pricePerGramFen" dc:"克价，单位分每克；正十进制字符串，最多10位整数和6位小数，不自动舍入" eg:"20.123456"`
	PricingParams   PricingParams `json:"pricingParams" dc:"精确估重参数；省略weightFactor时使用1" eg:"{\"weightFactor\":\"1\"}"`
	Sort            int           `json:"sort" dc:"展示顺序，数值越小越靠前；相同时按材料主键倒序" eg:"0"`
	Status          string        `json:"status" dc:"材料状态：active启用、disabled停用；客户目录只返回启用材料" eg:"active"`
	Version         int           `json:"version" dc:"乐观锁版本；新增时为0，更新时提交上次读取的版本" eg:"0"`
}

// Material is the current master projection; orders maintain their own immutable copy.
type Material struct {
	ID int64 `json:"id" dc:"材料业务主键" eg:"1"`
	MaterialInput
	CreatedAt int64 `json:"createdAt" dc:"创建时间，Unix timestamp in milliseconds" eg:"1796006400000"`
	UpdatedAt int64 `json:"updatedAt" dc:"更新时间，Unix timestamp in milliseconds" eg:"1796006400000"`
}

// Customer carries business attribution and the public host account identifier only.
type Customer struct {
	ID                 int64  `json:"id" dc:"客户业务主键" eg:"1"`
	HostUserID         string `json:"hostUserId" dc:"官方usercap用户域标识，仅平台客户列表返回" eg:"1001"`
	ShopID             int64  `json:"shopId" dc:"注册前首次有效扫码绑定的商户主键；0表示未绑定，已注册且为0时为平台直客" eg:"1"`
	ShopName           string `json:"shopName" dc:"永久归属商户名称；未绑定时为空字符串" eg:"速立印大学城店"`
	BoundAt            int64  `json:"boundAt" dc:"首次绑定时间，Unix timestamp in milliseconds；未绑定时为0" eg:"1796006400000"`
	Remark             string `json:"remark" dc:"平台内部业务备注，不返回客户接口" eg:"联系前请确认课程安排"`
	Nickname           string `json:"nickname" dc:"宿主用户能力返回的昵称；不可见或缺失时为空，不复制账号资料" eg:"张同学"`
	RegisteredAt       int64  `json:"registeredAt" dc:"业务注册确认时间，Unix timestamp in milliseconds；未确认时为0" eg:"1796006400000"`
	OrdersCount        int64  `json:"ordersCount" dc:"客户历史订单数，含未付款和已取消订单" eg:"3"`
	PaidGoodsAmountFen int64  `json:"paidGoodsAmountFen" dc:"历史收款订单的商品实付累计，整数分，退款不冲减此历史值" eg:"12000"`
	LastOrderAt        int64  `json:"lastOrderAt" dc:"最近下单时刻，Unix timestamp in milliseconds；无订单时为0" eg:"1796006400000"`
}

// PublicCustomer exposes only the authenticated customer's immutable shop attribution.
type PublicCustomer struct {
	ID       int64  `json:"id" dc:"当前客户的业务主键" eg:"1"`
	ShopID   int64  `json:"shopId" dc:"注册前首次有效扫码绑定的商户主键，平台直客为0" eg:"1"`
	ShopName string `json:"shopName" dc:"永久归属商户名称，平台直客为空字符串" eg:"速立印大学城店"`
	BoundAt  int64  `json:"boundAt" dc:"首次绑定时间，Unix timestamp in milliseconds；平台直客为0" eg:"1796006400000"`
}

// MemberInput assigns one account's shop scope; host roles remain host-owned.
type MemberInput struct {
	HostUserID string `json:"hostUserId" dc:"宿主账号标识，启用时须可见，撤销时须已关联本店" eg:"1001"`
	Status     string `json:"status" dc:"商户账号映射状态：active允许访问本店、disabled撤销本店访问" eg:"active"`
}

// Member exposes an account-to-shop scope without credentials.
type Member struct {
	ID     int64 `json:"id" dc:"商户账号映射主键" eg:"1"`
	ShopID int64 `json:"shopId" dc:"账号所属商户主键" eg:"1"`
	MemberInput
}

// AddressInput represents a customer's saved recipient and optional default selection.
type AddressInput struct {
	ReceiverName  string `json:"receiverName" dc:"收件人姓名，最多64字符且不超过100字节" eg:"王先生"`
	ReceiverPhone string `json:"receiverPhone" dc:"收件人联系电话，最多20字节" eg:"13800000002"`
	Province      string `json:"province" dc:"收件地址所在省" eg:"四川省"`
	City          string `json:"city" dc:"收件地址所在市" eg:"成都市"`
	District      string `json:"district" dc:"收件地址所在区县；未填写时为空字符串" eg:"武侯区"`
	Address       string `json:"address" dc:"详细收件地址，最多200字节" eg:"学府路1号3栋101室"`
	IsDefault     bool   `json:"isDefault" dc:"是否为默认地址；设为true时原默认地址自动取消" eg:"true"`
}

// Address returns only the caller's address-book entries.
type Address struct {
	ID     int64  `json:"id" dc:"当前客户拥有的地址簿记录主键" eg:"1"`
	Digest string `json:"digest" dc:"下单时原样提交的收件信息摘要，不含默认地址标记" eg:"b7ff466aabbcebdd122523c9ef15668ea7387f54bfc1cc04ebe94df6a1ee7075"`
	AddressInput
}
