// This file declares browser OAuth redirects; host tokens are exchanged through the official identity owner.
package v1

import "github.com/gogf/gf/v2/frame/g"

// AuthorizeReq starts official-account web authorization with a fixed same-origin return location.
type AuthorizeReq struct {
	g.Meta   `path:"/auth/wechat/authorize" method:"get" tags:"微信" summary:"公众号网页授权" dc:"返回302至微信snsapi_base授权页，使用限时HttpOnly cookie绑定state；仅保留规范商户码，不接受任意返回地址。" mime:"text/html"`
	ShopCode string `json:"shopCode" in:"query" v:"length:0,32" dc:"可选商户来源码；登录后首次有效扫码即可永久绑定，业务注册前也可绑定，注册不改变归属" eg:"L3DP_DEMO_SHOP_1"`
}

// AuthorizeRes is an HTTP redirect, with no host/provider token in its URL.
type AuthorizeRes struct {
	g.Meta `mime:"text/html"`
}

// CallbackReq receives the provider-issued one-use code and browser-bound state.
type CallbackReq struct {
	g.Meta `path:"/auth/wechat/callback" method:"get" tags:"微信" summary:"公众号网页授权回调" dc:"校验state cookie后服务端换取OpenID、调用官方身份开户与宿主会话，通过官方一次性handoff跳转H5；URL不包含JWT。" mime:"text/html"`
	Code   string `json:"code" in:"query" v:"length:0,256" dc:"微信OAuth一次性code" eg:"official-oauth-code"`
	State  string `json:"state" in:"query" v:"length:0,128" dc:"发起授权时服务端随机生成的state" eg:"0123456789abcdef0123456789abcdef"`
}

// CallbackRes carries only a server-controlled HTTP redirect.
type CallbackRes struct {
	g.Meta `mime:"text/html"`
}
