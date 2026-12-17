// This file declares read-only customer pricing and separately authorized platform policy management.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// GetReq reads all policy options, including disabled choices, for platform editing.
type GetReq struct {
	g.Meta `path:"/platform/pricing" method:"get" tags:"计价规则" summary:"查询计价规则" dc:"读取单一版本的开机、配送、加急和后处理规则，配送按整单重量计算，不复制宿主配置系统。" permission:"l3dp:pricing:read"`
}

// GetRes is the complete policy projection.
type GetRes struct{ pricing.Policy }

// UpdateReq conditionally replaces the one atomic fee policy.
type UpdateReq struct {
	g.Meta `path:"/platform/pricing" method:"put" tags:"计价规则" summary:"更新计价规则" dc:"完整提交版本、单件最低材料费、开机费、制作加急费、整单包装重量和标快特快首重续重参数和后处理数组，无后处理时提交空数组。每项后处理须包含代码、名称、费率和启用状态。加急和后处理费率为0至10000整数基点，固定费用为非负整数分，允许0。成功后版本加1。" permission:"l3dp:pricing:write"`
	pricing.Policy
}

// UpdateRes returns the new authoritative version.
type UpdateRes struct{ pricing.Policy }

// PublicReq has no management grant and only exposes customer-selectable current prices.
type PublicReq struct {
	g.Meta `path:"/pricing" method:"get" tags:"客户计价" summary:"当前可选计价" dc:"已登录用户读取当前开机、配送、加急及启用后处理规则；仅用于报价选择，不接受客户端提交价格。"`
}

// PublicRes carries no private settings or disabled choices.
type PublicRes struct{ pricing.Policy }
