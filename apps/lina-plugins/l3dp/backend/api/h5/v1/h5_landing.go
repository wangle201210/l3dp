// Package v1 declares the stable, version-independent H5 merchant entry.
package v1

import "github.com/gogf/gf/v2/frame/g"

// LandingReq accepts only a merchant source code, never a client-selected redirect target.
type LandingReq struct {
	g.Meta   `path:"/h5" method:"get" tags:"客户网页" summary:"打开打印客户网页" dc:"匿名返回客户H5页面，浏览器地址保持稳定且不包含插件版本；商户码仅作来源，页面不绑定客户或接收任意跳转URL。" mime:"text/html"`
	ShopCode string `json:"shopCode" in:"query" v:"length:0,32" dc:"可选商户来源码" eg:"L3DP_DEMO_SHOP_1"`
}

// LandingRes is the public HTML document at the stable customer URL.
type LandingRes struct {
	g.Meta `mime:"text/html"`
}
