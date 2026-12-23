// Package modeling owns customer model geometry and exact immediate quotations, reusing host files and private storage.
package modeling

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/grpool"
	"io"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
	"lina-plugin-l3dp/backend/internal/service/pricing"
	"time"
)

// MaxSourceBytes is the distinct-model-per-order source ceiling; quantities and duplicate selections do not multiply it.
const MaxSourceBytes int64 = 500 * 1024 * 1024

// MaxUploadBytes is the independently confirmed hard ceiling for one newly uploaded or registered source: exactly 100 MiB.
const MaxUploadBytes int64 = 100 * 1024 * 1024

// Config contains deployment-owned resource budgets for the linked volume3D SDK.
type Config struct {
	// RetentionDays is the inactivity window for private model archives. Zero defaults to 30 days.
	RetentionDays int
	// StrictSTL requires intersection checks even for a single closed shell.
	StrictSTL bool
	// StrictCAD unions STP/STEP solids before calculating volume.
	StrictCAD    bool
	MaxBytes     int64
	MaxTriangles int
	// ParseTimeout is checked around synchronous SDK execution; native calculations cannot be forcibly interrupted.
	ParseTimeout time.Duration
}

// Metrics is a stable model-domain geometry projection, with base-ten strings for exact downstream pricing.
type Metrics struct {
	VolumeCM3    string    `json:"volumeCm3" dc:"计价体积，estimated为真时为估算值，立方厘米，十进制字符串" eg:"1.000000000000"`
	DimensionsMM [3]string `json:"dimensionsMm" dc:"模型三维尺寸，毫米" eg:"[\"10\",\"10\",\"10\"]"`
	Unit         string    `json:"unit" dc:"归一化单位mm" eg:"mm"`
	UnitAssumed  bool      `json:"unitAssumed" dc:"源格式无单位时是否采用毫米假设" eg:"false"`
	Estimated    bool      `json:"estimated,omitempty" dc:"是否按交叉核验后的估算体积计价，缺省为否" eg:"false"`
	Watertight   bool      `json:"watertight" dc:"是否为封闭实体" eg:"true"`
	Triangles    int       `json:"triangles" dc:"原生网格三角面数，STEP实体可为0" eg:"12"`
}

// Model exposes customer-owned geometry and parsing state without object paths or other customers' identity.
type Model struct {
	Version   int     `json:"version" dc:"当前模型版本，删除和重新解析时提交读取值" eg:"2"`
	ID        int64   `json:"id" dc:"模型主键" eg:"1"`
	FileID    string  `json:"fileId" dc:"本人模型文件标识" eg:"1"`
	Filename  string  `json:"filename" dc:"登记时原始文件名的快照；旧记录可为空，展示回退模型编号" eg:"gear.stl"`
	SizeBytes int64   `json:"sizeBytes" dc:"注册时服务端实际读取的原始模型字节数；新登记最多104857600，历史记录保留原快照" eg:"1024"`
	Extension string  `json:"extension" dc:"stl、stp或step" eg:"stl"`
	Status    string  `json:"status" dc:"pending待解析、processing解析中、ready可报价、failed失败" eg:"ready"`
	Metrics   Metrics `json:"metrics" dc:"服务端计量指标，尚未解析时为空值" eg:"{\"volumeCm3\":\"1\",\"dimensionsMm\":[\"10\",\"10\",\"10\"],\"unit\":\"mm\",\"unitAssumed\":true,\"watertight\":true,\"triangles\":12}"`
	Error     string  `json:"error" dc:"解析失败时可读说明" eg:""`
	CreatedAt int64   `json:"createdAt" dc:"创建时刻，Unix timestamp in milliseconds" eg:"1796040000000"`
	ParsedAt  int64   `json:"parsedAt" dc:"解析完成时刻，Unix timestamp in milliseconds；未完成为0" eg:"1796040000000"`
}

// UploadedFile identifies a private model archive and its server-verified size.
type UploadedFile struct {
	FileID    string `json:"fileId" dc:"本人模型文件标识，后续传模型登记接口" eg:"1"`
	Filename  string `json:"filename" dc:"上传的原始文件名，仅支持stl、stp、step" eg:"model.stl"`
	SizeBytes int64  `json:"sizeBytes" dc:"服务端实际读取的文件字节数，单文件最多104857600" eg:"1024"`
}

// Page returns a bounded model result without per-item follow-up file requests.
type Page struct {
	Items []Model `json:"items" dc:"当前页模型" eg:"[]"`
	Total int     `json:"total" dc:"模型总数" eg:"1"`
}

// QuoteItemInput identifies one owned model, enabled material and positive print quantity.
type QuoteItemInput struct {
	ModelID          int64    `json:"modelId" v:"required|min:1" dc:"本人已完成解析的模型" eg:"1"`
	MaterialID       int64    `json:"materialId" v:"required|min:1" dc:"有效材料主键" eg:"1"`
	Quantity         int      `json:"quantity" v:"required|between:1,10000" dc:"打印数量，1至10000" eg:"1"`
	PostProcessCodes []string `json:"postProcessCodes" dc:"本明细选中的启用后处理编码，省略为空；最多50项，不重复" eg:"[\"polish\"]"`
}

// QuoteItem is the exact commercial calculation ordering must snapshot after recomputing the confirmed amount.
type QuoteItem struct {
	ModelID          int64           `json:"modelId" dc:"模型主键" eg:"1"`
	MaterialID       int64           `json:"materialId" dc:"材料主键" eg:"1"`
	Quantity         int             `json:"quantity" dc:"打印数量" eg:"1"`
	EstimatedWeightG string          `json:"estimatedWeightG" dc:"单件耗材估重，十进制克" eg:"1.240000"`
	UnitAmountFen    int64           `json:"unitAmountFen" dc:"单件材料和开机费用合计，整数分" eg:"25"`
	GoodsAmountFen   int64           `json:"goodsAmountFen" dc:"该明细商品金额，整数分" eg:"25"`
	MaterialSnapshot json.RawMessage `json:"materialSnapshot" dc:"成交所需材料参数快照" eg:"{}"`
	PrintSpec        json.RawMessage `json:"printSpec" dc:"最终尺寸和体积快照" eg:"{}"`
	PricingSnapshot  json.RawMessage `json:"pricingSnapshot" dc:"精确十进制参数和舍入快照" eg:"{}"`
}

// Quotation freezes one server policy version across geometry goods, per-piece services and whole-order charges.
type Quotation struct {
	QuoteDigest       string          `json:"quoteDigest" dc:"服务端报价摘要，确认下单时须原样提交" eg:"b7ff466aabbcebdd122523c9ef15668ea7387f54bfc1cc04ebe94df6a1ee7075"`
	Items             []QuoteItem     `json:"items" dc:"报价明细" eg:"[]"`
	GoodsAmountFen    int64           `json:"goodsAmountFen" dc:"商品金额合计，整数分" eg:"25"`
	SourceSizeBytes   int64           `json:"sourceSizeBytes" dc:"本次所选不同模型原件字节数去重合计，不乘打印数量，每单最多524288000" eg:"1024"`
	ShippingAmountFen int64           `json:"shippingAmountFen" dc:"本单运费，服务端计费策略计算，整数分" eg:"0"`
	RushAmountFen     int64           `json:"rushAmountFen" dc:"本单选择加急产生的费用，整数分；未选择为0" eg:"0"`
	TotalAmountFen    int64           `json:"totalAmountFen" dc:"商品费用加运费、加急费后的应付合计，整数分" eg:"25"`
	PricingSnapshot   json.RawMessage `json:"pricingSnapshot" dc:"配置版本、材料、开机、后处理、运费和加急收费快照" eg:"{}"`
}

// PlatformModel adds only safe parsing controls to the existing model projection.
type PlatformModel struct {
	Model
	AttemptCount       int   `json:"attemptCount" dc:"本轮总解析尝试次数，包含平台故障，不是文件失败上限" eg:"4"`
	SourceFailureCount int   `json:"sourceFailureCount" dc:"本轮与文件自身相关的失败次数，上限3；平台故障不增加" eg:"1"`
	NextActionAt       int64 `json:"nextActionAt" dc:"允许再次尝试时刻，Unix timestamp in milliseconds；终态忽略" eg:"1796040000000"`
}

// PlatformPage retains the bounded page shape without exposing ORM or storage details.
type PlatformPage struct {
	Items []PlatformModel `json:"items" dc:"当前页模型解析记录" eg:"[]"`
	Total int             `json:"total" dc:"该客户模型总数" eg:"1"`
}

// Preview holds an authorized representation. NotModified omits Body, otherwise the caller must close it.
type Preview struct {
	ETag        string
	NotModified bool
	Body        io.ReadCloser
	SizeBytes   int64
	Format      string
	ContentType string
	Filename    string
}

// Service keeps customer visibility on all public reads and preserves model sources independently of host file deletion.
type Service interface {
	// Upload requires a registered customer and archives one supported source through host Storage with an unrelaxable 100 MiB ceiling; size=0 means unknown.
	Upload(ctx context.Context, filename string, reader io.Reader, size int64) (UploadedFile, error)
	// Register validates and archives an owned file and immediately submits due models after standalone writes; caller-owned transactions defer to recovery.
	Register(ctx context.Context, fileID string) (Model, error)
	// Delete removes a registered customer’s own model at its last-read version, preserving historical order snapshots.
	Delete(ctx context.Context, id int64, version int) error
	// List returns a page of the customer's own models, optionally restricted to at most 100 positive IDs.
	List(ctx context.Context, page, pageSize int, ids ...int64) (Page, error)
	// ListForCustomer requires platform customer-read permission and whole-platform scope; it returns a bounded parsing projection without private source paths.
	ListForCustomer(ctx context.Context, customerID int64, page, pageSize int) (PlatformPage, error)
	// Reparse requires platform review permission and the last-read version; only failed or deferred-error models without order references can restart, preserving original bytes.
	Reparse(ctx context.Context, id int64, version int) error
	// Get returns an owned model or a uniform not-found error for absent/out-of-scope IDs.
	Get(ctx context.Context, id int64) (Model, error)
	// OpenPreview authorizes a ready model by customer ownership or platform customer-read scope and returns a streamed read-only body:
	// only one exact customer validator in ifNoneMatch permits a bodyless result. Empty or stale validators stream unchanged bytes.
	// Each node admits at most 64 open streams and 2 per viewer
	// (CodePreviewBusy beyond that); sources over 100 MiB or STL meshes over 2,000,000 measured faces return CodePreviewTooLarge. Metrics and retry state never change.
	OpenPreview(ctx context.Context, id int64, platform bool, ifNoneMatch ...string) (*Preview, error)
	// Process serializes trusted immediate/recovery work and claims one persisted model; no client metrics or caller-provided object paths are accepted.
	Process(ctx context.Context, id int64) error
	// ProcessPending processes at most 50 records within four minutes; only file failures exhaust the budget, while platform outages keep backing off.
	ProcessPending(ctx context.Context, limit int) error
	// CleanupExpired is a host-only scheduled operation. It removes inactive archives in bounded batches and preserves order history.
	CleanupExpired(ctx context.Context) error
	// Quote batches owned models and active materials, calculates exact commodity fen and returns immutable snapshot values without creating a quotation entity.
	Quote(ctx context.Context, items []QuoteItemInput, expedited bool, product domain.ShippingProduct) (Quotation, error)
	// QuoteForOrder additionally checks the distinct private sources once before a new commercial order.
	QuoteForOrder(ctx context.Context, items []QuoteItemInput, expedited bool, product domain.ShippingProduct) (Quotation, error)
}

// serviceImpl shares host capabilities and owns only bounded local execution budgets; durable work remains in the model table.
type serviceImpl struct {
	access         access.Service
	files          filecap.Service
	storage        storagecap.Service
	config         Config
	pricing        pricing.Service
	parsePool      *grpool.Pool
	parseAdmission chan struct{}
	parsePermit    chan struct{}
	previewGate    *previewGate
	// parseGeometry defaults to the linked SDK adapter; instance-owned substitution is limited to deterministic failure tests.
	parseGeometry func(context.Context, geometry.Format, []byte, geometry.Config) (geometry.Metrics, error)
}

var _ Service = (*serviceImpl)(nil)

// New validates dependencies and applies bounded technical defaults; these are resource budgets, not commercial promises.
func New(a access.Service, f filecap.Service, s storagecap.Service, p pricing.Service, c Config) (Service, error) {
	if a == nil || f == nil || s == nil || p == nil {
		return nil, gerror.New("modeling requires access, official files, official storage and shared pricing")
	}
	if c.MaxBytes <= 0 {
		c.MaxBytes = MaxUploadBytes
	}
	if c.RetentionDays < 0 || c.RetentionDays > 365000 {
		return nil, gerror.New("invalid model retention period")
	}
	if c.RetentionDays == 0 {
		c.RetentionDays = 30
	}
	if c.MaxBytes > MaxUploadBytes {
		return nil, gerror.New("single model source budget must not exceed 100 MiB")
	}
	if c.MaxTriangles <= 0 {
		c.MaxTriangles = 2_000_000
	}
	if c.ParseTimeout <= 0 {
		c.ParseTimeout = 2 * time.Minute
	}
	return &serviceImpl{
		access: a, files: f, storage: s, pricing: p, config: c,
		parsePool: grpool.New(1), parseAdmission: make(chan struct{}, 16), parsePermit: make(chan struct{}, 1), previewGate: newPreviewGate(),
		parseGeometry: geometry.Parse,
	}, nil
}
