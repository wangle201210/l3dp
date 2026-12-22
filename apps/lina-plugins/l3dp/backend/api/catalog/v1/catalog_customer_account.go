// Customer account operations use the protected catalog route group and the host super-admin grant.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
)

// CustomerAccountReq reads one masked account without enumerating all external identities.
type CustomerAccountReq struct {
	g.Meta `path:"/platform/customers/{id}/account" method:"get" tags:"客户" summary:"账号绑定详情" dc:"平台超级管理员按可见客户读取登录手机号及当前公众号绑定摘要，不返回完整微信标识。" permission:"*:*:*"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"客户业务主键" eg:"12"`
}

// CustomerAccountRes excludes the raw identity and credentials.
type CustomerAccountRes struct{ wxauth.Account }

// CustomerOpenIDReq explicitly requests an audited clipboard disclosure for a current binding.
type CustomerOpenIDReq struct {
	g.Meta  `path:"/platform/customers/{id}/account/openid" method:"get" tags:"客户" summary:"复制客户微信标识" dc:"以当前绑定版本核实客户，按需提取当前公众号的微信标识并记录复制操作。" permission:"*:*:*"`
	ID      int64  `json:"id" in:"path" v:"required|min:1" dc:"客户业务主键" eg:"12"`
	Version string `json:"version" in:"query" v:"required|length:64,64" dc:"当前账号绑定版本" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
}

// CustomerOpenIDRes contains only the current OpenID, without app or binding generation.
type CustomerOpenIDRes struct {
	OpenID string `json:"openId" dc:"当前公众号的微信用户标识" eg:"exampleOpenID12345678"`
}

// CustomerReleaseReq is a versioned, explicitly confirmed lifecycle command.
type CustomerReleaseReq struct {
	g.Meta        `path:"/platform/customers/{id}/account/release" method:"post" tags:"客户" summary:"释放客户登录绑定" dc:"仅解除微信关联，或同时释放登录手机号和找回密码邮箱并停用原账号。保留原客户历史订单、模型和归属。" permission:"*:*:*"`
	ID            int64  `json:"id" in:"path" v:"required|min:1" dc:"客户业务主键" eg:"12"`
	Version       string `json:"version" v:"required|length:64,64" dc:"二次确认时的绑定版本" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
	ReleaseMobile *bool  `json:"releaseMobile" v:"required" dc:"为真时同时释放登录手机号和找回密码邮箱并停用原账号，为假仅解绑微信" eg:"false"`
}

// CustomerReleaseRes acknowledges a committed release.
type CustomerReleaseRes struct{}
