// This file declares platform refund inspection and explicit provider-backed reconciliation without issuing new refunds.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/payment"
)

// PlatformRefundReq reads one existing business refund under platform order scope.
type PlatformRefundReq struct {
	g.Meta `path:"/platform/orders/{id}/refund" method:"get" tags:"支付" summary:"查看订单退款处理" dc:"读取原退款及人工核对信息；不向第三方发起退款或查询。" permission:"l3dp:orders:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"原订单业务主键" eg:"1"`
}

// PlatformRefundRes returns the safe platform reconciliation projection.
type PlatformRefundRes struct{ service.Refund }

// ReconcileRefundReq specifies an already handled provider refund; input alone can never mark success.
type ReconcileRefundReq struct {
	g.Meta   `path:"/platform/orders/{id}/refund/reconciliation" method:"post" tags:"支付" summary:"核实人工处理退款" dc:"只查询填写的三润退款商户单号，核对当前应用、原支付、全额及成功状态后收尾；要求平台订单读取及财务打款权限，不新增退款请求。" permission:"l3dp:finance:pay"`
	ID       int64  `json:"id" in:"path" v:"required|min:1" dc:"原订单业务主键" eg:"1"`
	Version  int    `json:"version" v:"min:0" dc:"上次读取的退款版本，过期拒绝" eg:"2"`
	RefundNo string `json:"refundNo" v:"required|length:1,64" dc:"支付平台已处理的退款商户单号，可用原号；服务端查询成功且关联全额一致才确认" eg:"R20261130001"`
}

// ReconcileRefundRes acknowledges only a verified provider refund outcome.
type ReconcileRefundRes struct{}
