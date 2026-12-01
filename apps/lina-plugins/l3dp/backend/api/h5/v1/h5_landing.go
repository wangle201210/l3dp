// Package v1 declares the stable, version-independent H5 merchant entry.
package v1

import "github.com/gogf/gf/v2/frame/g"

// LandingReq accepts only a merchant source code, never a client-selected redirect target.
type LandingReq struct {
	g.Meta   `path:"/h5" method:"get" tags:"客户网页" summary:"打开打印客户网页" dc:"匿名302跳转当前插件版本的客户H5，仅透传规范商户码，不绑定客户、不传令牌或任意URL。" mime:"text/html"`
	ShopCode string `json:"shopCode" in:"query" v:"length:0,32" dc:"可选商户来源码" eg:"L3DP_DEMO_SHOP_1"`
}

// LandingRes is a redirect to an embedded public asset.
type LandingRes struct {
	g.Meta `mime:"text/html"`
}
