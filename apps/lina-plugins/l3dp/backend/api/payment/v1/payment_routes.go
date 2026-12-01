// This file declares customer payment and unpaid-cancellation routes; no client amount is accepted.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/payment"
)

// CreateReq starts the persisted order's selected official payment scenario.
type CreateReq struct {
	g.Meta  `path:"/customer/orders/{id}/payment" method:"post" tags:"支付" summary:"发起微信支付" dc:"按订单应付发起支付；JSAPI仅从当前用户同AppID下的已验证官方绑定身份读取OpenID，H5不使用OpenID，付款IP由服务端根据连接对端及受信代理规则取得；不接受客户端金额、OpenID或付款IP。"`
	Channel service.Channel `json:"channel" v:"required|in:jsapi,h5" dc:"公众号内选jsapi；微信外选h5。不接受金额、OpenID或付款IP。" eg:"h5"`
	ID      int64           `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// CreateRes returns signed official invocation parameters.
type CreateRes struct{ service.Payment }

// GetReq queries an owned payment using its original merchant number.
type GetReq struct {
	g.Meta `path:"/customer/payments/{number}" method:"get" tags:"支付" summary:"查询支付结果" dc:"查询本人支付单并核验第三方结果，不可读取他人支付。"`
	Number string `json:"number" in:"path" v:"required|length:1,40" dc:"支付业务单号" eg:"P20261130001"`
}

// GetRes returns verified payment facts.
type GetRes struct{ service.Payment }

// CancelReq closes remote attempts before cancelling an unpaid commercial order.
type CancelReq struct {
	g.Meta `path:"/customer/orders/{id}" method:"delete" tags:"支付" summary:"取消未付款订单" dc:"先查单关单，已付款订单不能按未付取消。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// CancelRes acknowledges cancellation only after all remote attempts are safely closed.
type CancelRes struct{}
