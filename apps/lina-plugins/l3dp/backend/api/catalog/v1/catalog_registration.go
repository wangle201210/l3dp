// This file exposes explicit registration confirmation independently of host login, nickname and address-phone maintenance.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// RegistrationGetReq reads only the current user's printing registration state.
type RegistrationGetReq struct {
	g.Meta `path:"/customer/registration" method:"get" tags:"客户注册" summary:"注册状态" dc:"微信登录后查询本人是否已确认注册及首次商户归属；读取不会创建档案。"`
}

// RegistrationGetRes returns the caller's safe registration projection.
type RegistrationGetRes struct{ catalog.Registration }

// RegistrationCreateReq confirms registration without requiring another password, phone or nickname.
type RegistrationCreateReq struct {
	g.Meta `path:"/customer/registration" method:"post" tags:"客户注册" summary:"确认注册" dc:"微信登录后主动确认注册，再允许上传及下单；重复确认返回原确认时刻，不改商户。昵称可选并通过宿主PUT /user/profile维护，手机号在收货地址填写。"`
}

// RegistrationCreateRes returns the immutable confirmation and current permanent attribution.
type RegistrationCreateRes struct{ catalog.Registration }
