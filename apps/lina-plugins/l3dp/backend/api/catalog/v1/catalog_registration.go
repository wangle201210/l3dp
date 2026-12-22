// This file exposes explicit registration confirmation independently of host login, nickname and address-phone maintenance.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// RegistrationGetReq reads only the current user's printing registration state.
type RegistrationGetReq struct {
	g.Meta `path:"/customer/registration" method:"get" tags:"客户注册" summary:"注册状态" dc:"登录后查询本人的打印业务注册状态和商户归属。已注册且无归属商户时为平台直客，读取不会创建档案。"`
}

// RegistrationGetRes returns the caller's safe registration projection.
type RegistrationGetRes struct{ catalog.Registration }

// RegistrationCreateReq confirms registration without requiring another password, phone or nickname.
type RegistrationCreateReq struct {
	g.Meta `path:"/customer/registration" method:"post" tags:"客户注册" summary:"确认注册" dc:"登录后主动确认打印业务注册，再允许上传及下单。确认时未绑定商户的客户永久保留平台直客身份；重复确认返回原确认时刻和归属。昵称可选并通过宿主PUT /user/profile维护，收货电话独立填写。"`
}

// RegistrationCreateRes returns the immutable confirmation and current permanent attribution.
type RegistrationCreateRes struct{ catalog.Registration }

// BindWechatReq links the verified browser identity to the authenticated mobile customer only.
type BindWechatReq struct {
	g.Meta `path:"/customer/wechat" method:"post" tags:"客户注册" summary:"绑定微信与手机号账号" dc:"使用本人刚通过手机号和密码取得的宿主会话绑定一次性微信身份，不允许账号合并或转绑。"`
	State  string `json:"state" v:"required|length:64,64" dc:"本次首次授权的浏览器校验值" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
}

// BindWechatRes confirms ownership without returning identifiers.
type BindWechatRes struct{}

// WechatProfileReq requests profile consent for the current user's existing WeChat link.
type WechatProfileReq struct {
	g.Meta `path:"/customer/wechat/profile-authorizations" method:"post" tags:"客户注册" summary:"授权使用微信资料" dc:"仅为本人已关联的微信发起头像和昵称授权，不能切换登录账号。"`
}

// WechatProfileRes returns only the fixed WeChat consent destination.
type WechatProfileRes struct {
	URL string `json:"url" dc:"微信资料授权地址，只能跳转到微信官方授权页" eg:"https://open.weixin.qq.com/connect/oauth2/authorize"`
}
