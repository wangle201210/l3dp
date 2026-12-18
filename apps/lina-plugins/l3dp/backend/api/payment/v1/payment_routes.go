// This file declares customer payment and unpaid-cancellation routes; no client amount is accepted.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/payment"
)

// CreateReq starts the persisted order's selected official payment scenario.
type CreateReq struct {
	g.Meta     `path:"/customer/orders/{id}/payment" method:"post" tags:"支付" summary:"发起支付" dc:"按本人订单应付金额发起三润微信内支付、微信扫码或支付宝网页支付；与登录方式无关，付款IP由服务端根据连接对端及受信代理规则取得；不接受客户端金额、OpenID或付款IP，扫码和网页返回均不代表收款成功。"`
	WechatCode string          `json:"wechatCode" v:"length:0,256" dc:"仅微信内支付必填，一次性公众号网页授权码，其他渠道不传" eg:"exampleCode"`
	Channel    service.Channel `json:"channel" v:"required|in:jsapi,wx_native,ali_wap" dc:"jsapi微信内支付；wx_native微信扫码；ali_wap支付宝网页。不接受金额、OpenID或付款IP。" eg:"wx_native"`
	ID         int64           `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// CreateRes returns verified gateway payment credentials.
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
