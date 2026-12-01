// This file declares advisory factory matching without altering the order's existing assignment workflow.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// FactorySuggestionsReq checks both order visibility and factory read permission in the service boundary.
type FactorySuggestionsReq struct {
	g.Meta `path:"/platform/orders/{id}/factory-suggestions" method:"get" tags:"工厂推荐" summary:"推荐承接工厂" dc:"只对审核通过的待生产订单推荐覆盖全部成交工艺且有配置队列空间的工厂；同城优先、队列少优先，返回最多20项，不执行派单。" permission:"l3dp:factories:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"待生产订单主键" eg:"1"`
}

// FactorySuggestionsRes is bounded and carries an explicit reason when automatic recommendations are unavailable.
type FactorySuggestionsRes struct{ catalog.FactorySuggestions }
