// This file declares browser OAuth redirects; host tokens are exchanged through the official identity owner.
package v1

import "github.com/gogf/gf/v2/frame/g"

// AuthorizeReq starts official-account web authorization with a fixed same-origin return location.
type AuthorizeReq struct {
	g.Meta   `path:"/auth/wechat/authorize" method:"get" tags:"微信" summary:"公众号网页授权" dc:"返回302至微信静默或资料授权页，使用限时HttpOnly cookie绑定state；仅保留规范商户码，不接受任意返回地址。" mime:"text/html"`
	Profile  bool   `json:"profile" in:"query" dc:"默认false使用静默登录，true单独申请微信昵称和头像" eg:"false"`
	ShopCode string `json:"shopCode" in:"query" v:"length:0,32" dc:"可选商户来源码；登录后首次有效扫码即可永久绑定，业务注册前也可绑定，注册不改变归属" eg:"SHOP_001"`
}

// AuthorizeRes is an HTTP redirect, with no host/provider token in its URL.
type AuthorizeRes struct {
	g.Meta `mime:"text/html"`
}

// CallbackReq receives the provider-issued one-use code and browser-bound state.
type CallbackReq struct {
	g.Meta `path:"/auth/wechat/callback" method:"get" tags:"微信" summary:"公众号网页授权回调" dc:"校验state cookie后服务端换取OpenID、已关联身份通过官方一次性handoff登录，未关联先回到H5选择账号；URL不包含JWT。" mime:"text/html"`
	Code   string `json:"code" in:"query" v:"length:0,256" dc:"微信OAuth一次性code" eg:"official-oauth-code"`
	State  string `json:"state" in:"query" v:"length:0,128" dc:"发起授权时服务端随机生成的state" eg:"0123456789abcdef0123456789abcdef"`
}

// CallbackRes carries only a server-controlled HTTP redirect.
type CallbackRes struct {
	g.Meta `mime:"text/html"`
}

// ContinueReq finalizes only the verified first login held by the initiating browser.
type ContinueReq struct {
	g.Meta `path:"/auth/wechat/accounts" method:"post" tags:"微信" summary:"使用独立微信账号" dc:"凭首次授权的浏览器票据创建微信账号并返回一次性交接码，不接受微信标识或手机号。"`
	State  string `json:"state" v:"required|length:64,64" dc:"本次首次授权的浏览器校验值" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
}

// ContinueRes carries the host's one-use exchange handle.
type ContinueRes struct {
	Handoff string `json:"handoff" dc:"宿主单次登录交接码" eg:"elh_example"`
}
