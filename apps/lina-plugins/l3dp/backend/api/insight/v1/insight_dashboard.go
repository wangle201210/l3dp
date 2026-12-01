// This file declares platform and exact-shop operating dashboards without client-controlled scope.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"lina-plugin-l3dp/backend/internal/service/insight"
)

// PlatformReq reads a bounded platform dashboard under its own permission.
type PlatformReq struct {
	g.Meta `path:"/platform/insights" method:"get" tags:"经营看板" summary:"平台经营看板" dc:"汇总北京时间今日与近7日经营事实、当前待办、最近8笔订单和工艺占比，不计算利润或产能利用率。" permission:"l3dp:dashboard:read"`
}

// PlatformRes is the stable operating projection.
type PlatformRes struct{ insight.PlatformDashboard }

// ShopReq never accepts an arbitrary shop identifier.
type ShopReq struct {
	g.Meta `path:"/shop/insights" method:"get" tags:"经营看板" summary:"本店经营概览" dc:"只汇总当前会话映射商户的交易、待办、最近订单和工艺数据，不泄露其他商户信息。" permission:"l3dp:shop:view"`
}

// ShopRes is confined to the actor's own shop.
type ShopRes struct{ insight.ShopDashboard }
