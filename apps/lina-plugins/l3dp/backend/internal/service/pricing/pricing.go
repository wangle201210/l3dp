// Package pricing maintains one versioned, plugin-owned fee policy through official host configuration and locks.
package pricing

import (
	"context"
	"lina-plugin-l3dp/backend/internal/domain"

	"github.com/gogf/gf/v2/errors/gerror"

	"lina-core/pkg/plugin/capability/hostconfigcap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Technical safety ceilings bound configuration and computation without setting commercial prices.
const (
	MaxFeeFen        int64 = 1_000_000_000
	MaxPostProcesses int   = 50
	MaxLines         int   = 100
	MaxQuantity      int   = 10000
)

// PostProcess is one optional order-wide service; code is stored in quote/order snapshots.
type PostProcess struct {
	Code    string `json:"code" dc:"后处理代码，1至32位小写字母数字、下划线或连字符，字母数字开头" eg:"polish"`
	Name    string `json:"name" dc:"后处理名称，1至64个字符" eg:"打磨"`
	RateBps int64  `json:"rateBps" dc:"整单后处理费率，0至10000基点，500表示5%" eg:"500"`
	Enabled bool   `json:"enabled" dc:"是否可供新订单选择；停用不修改已有订单快照" eg:"true"`
}

// Policy is the single atomic configuration document read once for a whole quotation.
type Policy struct {
	MinimumMaterialFen   int64         `json:"minimumMaterialFen" dc:"每件最低材料费，整数分，0至1000000000，默认100，0关闭" eg:"100"`
	StandardFirstWeightG int64         `json:"standardFirstWeightG" dc:"标快首重克数，1至1000000" eg:"1000"`
	StandardExtraWeightG int64         `json:"standardExtraWeightG" dc:"标快每个续重单位克数，1至1000000" eg:"1000"`
	StandardExtraFeeFen  int64         `json:"standardExtraFeeFen" dc:"标快每单位续重费，整数分，0至1000000000" eg:"200"`
	ExpressFirstWeightG  int64         `json:"expressFirstWeightG" dc:"特快首重克数，1至1000000" eg:"1000"`
	ExpressFirstFeeFen   int64         `json:"expressFirstFeeFen" dc:"特快首重费，整数分，0至1000000000" eg:"1200"`
	ExpressExtraWeightG  int64         `json:"expressExtraWeightG" dc:"特快每个续重单位克数，1至1000000" eg:"1000"`
	ExpressExtraFeeFen   int64         `json:"expressExtraFeeFen" dc:"特快每单位续重费，整数分，0至1000000000" eg:"300"`
	PackagingWeightG     int64         `json:"packagingWeightG" dc:"整单包装预留克数，0至1000000" eg:"200"`
	StartFeePerPieceFen  int64         `json:"startFeePerPieceFen" dc:"每件开机费，整数分，0至1000000000，默认0" eg:"0"`
	ShippingFeeFen       int64         `json:"shippingFeeFen" dc:"标快首重费，整数分，0至1000000000" eg:"800"`
	ExpeditedRateBps     int64         `json:"expeditedRateBps" dc:"整单加急制作费率，0至10000基点，默认2000即20%" eg:"2000"`
	PostProcesses        []PostProcess `json:"postProcesses" dc:"可配置后处理，最多50种，默认空；公开接口仅返回启用项" eg:"[]"`
	Version              int64         `json:"version" dc:"策略条件更新版本；初始为0，更新须提交读取版本，成功加1" eg:"0"`
}

// LineInput describes one line's quantity and chosen optional per-piece services.
type LineInput struct {
	EstimatedWeightG string   `json:"estimatedWeightG" dc:"服务端单件预计克重，正十进制数" eg:"25.01"`
	Quantity         int      `json:"quantity" dc:"本行打印件数，1至10000" eg:"1"`
	PostProcessCodes []string `json:"postProcessCodes" dc:"本行选择的启用后处理代码，不允许重复" eg:"[]"`
}

// CalculationInput describes a bounded whole-order choice, without accepting client prices.
type CalculationInput struct {
	MaterialGoodsAmountFen int64                  `json:"materialGoodsAmountFen" dc:"整单材料金额，分" eg:"1600"`
	ShippingProduct        domain.ShippingProduct `json:"shippingProduct" dc:"2标快或1特快，默认标快" eg:"2"`
	Lines                  []LineInput            `json:"lines" dc:"最多100行打印需求" eg:"[]"`
	Expedited              bool                   `json:"expedited" dc:"是否选择每单加急服务" eg:"false"`
}

// SelectedProcess retains historical fixed charges and the selected order-wide rate.
type SelectedProcess struct {
	Code          string `json:"code" dc:"选中后处理代码快照" eg:"polish"`
	Name          string `json:"name" dc:"选中后处理名称快照" eg:"打磨"`
	RateBps       int64  `json:"rateBps" dc:"整单服务费率基点" eg:"500"`
	UnitAmountFen int64  `json:"unitAmountFen,omitempty" dc:"历史订单按件收费单价，分" eg:"0"`
	AmountFen     int64  `json:"amountFen" dc:"整单后处理费，历史按件计价订单为行金额，整数分" eg:"0"`
}

// LineFees contains only fees that can be represented exactly per piece.
type LineFees struct {
	StartFeeFen int64
}

// Calculation is a fee-only snapshot; the caller adds geometry/material goods and retains these exact facts.
type Calculation struct {
	BasePrintingFen  int64
	ExpeditedRateBps int64
	PostProcesses    []SelectedProcess
	Shipping         ShippingSnapshot
	PolicyVersion    int64      `json:"policyVersion" dc:"本次整单采用的唯一策略版本" eg:"0"`
	Lines            []LineFees `json:"lines" dc:"与输入顺序一致的逐行费用" eg:"[]"`
	StartFeeFen      int64      `json:"startFeeFen" dc:"整单按件开机费合计，整数分" eg:"0"`
	PostProcessFen   int64      `json:"postProcessFen" dc:"整单后处理费合计，整数分" eg:"0"`
	ShippingFeeFen   int64      `json:"shippingFeeFen" dc:"每单运费，整数分，只计一次" eg:"0"`
	ExpeditedFeeFen  int64      `json:"expeditedFeeFen" dc:"每单加急费，整数分，只计一次" eg:"0"`
	TotalFeeFen      int64      `json:"totalFeeFen" dc:"所有附加费用合计，整数分，不包含基础耗材商品价" eg:"0"`
}

// Service reads policy through official sys_config and serializes version-checked writes through the host lock owner.
type Service interface {
	// Get requires pricing read permission and platform scope; absent policy returns zero charges and version zero.
	Get(context.Context) (Policy, error)
	// GetPublic accepts an authenticated platform user, returning only enabled choices and public charge values.
	GetPublic(context.Context) (Policy, error)
	// Update requires pricing write permission, validates all values and rejects stale versions or lock contention.
	Update(context.Context, Policy) (Policy, error)
}

type serviceImpl struct {
	access access.Service
	config hostconfigcap.SysConfigService
	locks  lockcap.Service
}

var _ Service = (*serviceImpl)(nil)

// New keeps the official shared configuration and lock backends explicit; no private cache or configuration table exists.
func New(a access.Service, h hostconfigcap.Service, l lockcap.Service) (Service, error) {
	if a == nil || h == nil || h.SysConfig() == nil || l == nil {
		return nil, gerror.New("pricing requires access, host sys_config and lock capabilities")
	}
	return &serviceImpl{access: a, config: h.SysConfig(), locks: l}, nil
}
