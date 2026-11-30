// This file declares the sole unauthenticated mini-program identity exchange; host token issuance remains official.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/wxauth"
)

// LoginReq accepts a one-use WeChat authorization code, never a client-asserted identity.
type LoginReq struct {
	g.Meta `path:"/auth/wechat" method:"post" tags:"微信" summary:"小程序微信登录" dc:"验证code2session后复用官方外部身份与宿主令牌，不自建账号会话。"`
	Code   string `json:"code" v:"required|length:1,512" dc:"微信wx.login返回的短期code" eg:"verified-login-code"`
}

// LoginRes contains only host-issued credentials.
type LoginRes struct{ service.Session }
