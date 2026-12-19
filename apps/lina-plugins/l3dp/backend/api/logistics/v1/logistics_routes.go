// This file declares platform-owned SF actions and scoped read-only shipping facts.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/logistics"
)

// PlatformGetReq reads visible order shipment facts.
type PlatformGetReq struct {
	g.Meta   `path:"/platform/orders/{id}/shipment" method:"get" tags:"物流" summary:"订单物流" dc:"查询当前会话有权查看的订单物流与近期轨迹。" permission:"l3dp:orders:read"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	TicketID int64 `json:"ticketId" in:"query" v:"min:0" dc:"补印工单主键，省略或0只查询原订单物流" eg:"5"`
}

// PlatformGetRes returns signed carrier facts.
type PlatformGetRes struct{ service.Detail }

// MerchantGetReq reads visible order shipment facts.
type MerchantGetReq struct {
	g.Meta `path:"/shop/orders/{id}/shipment" method:"get" tags:"物流" summary:"订单物流" dc:"查询当前会话有权查看的订单物流与近期轨迹。" permission:"l3dp:shop:view"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
}

// MerchantGetRes returns signed carrier facts.
type MerchantGetRes struct{ service.Detail }

// CustomerGetReq reads visible order shipment facts.
type CustomerGetReq struct {
	g.Meta   `path:"/customer/orders/{id}/shipment" method:"get" tags:"物流" summary:"订单物流" dc:"查询当前会话有权查看的订单物流与近期轨迹。"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	TicketID int64 `json:"ticketId" in:"query" v:"min:0" dc:"补印工单主键，省略或0只查询原订单物流" eg:"5"`
}

// CustomerGetRes returns signed carrier facts.
type CustomerGetRes struct{ service.Detail }

// CreateReq accepts package and scheduling facts, never a manual waybill.
type CreateReq struct {
	g.Meta `path:"/platform/orders/{id}/shipment" method:"post" tags:"物流" summary:"平台顺丰下单" dc:"仅待发货订单或该订单已完成补印的工单可预约，取件工厂和收件信息由服务端读取。" permission:"l3dp:logistics:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	service.Request
}

// CreateRes identifies the original carrier request.
type CreateRes struct{ service.Shipment }

// RetryReq queries before repeating the same idempotent carrier request.
type RetryReq struct {
	g.Meta `path:"/platform/shipments/{id}/retry" method:"post" tags:"物流" summary:"查询重试寄件" dc:"先查询顺丰受理结果，禁止另造请求号重复叫件。" permission:"l3dp:logistics:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"物流单主键" eg:"1"`
}

// RetryRes exposes recovered shipment status.
type RetryRes struct{ service.Shipment }

// CancelReq requests real provider cancellation before another shipment can be created.
type CancelReq struct {
	g.Meta `path:"/platform/shipments/{id}" method:"delete" tags:"物流" summary:"取消未揽收寄件" dc:"只有顺丰确认未受理或取消成功才释放活动运单限制，不能本地强制取消。" permission:"l3dp:logistics:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"物流单主键" eg:"1"`
}

// CancelRes acknowledges authenticated cancellation.
type CancelRes struct{}

// HandoverReq records the factory's confirmed parcel transfer without inventing an SF pickup.
type HandoverReq struct {
	g.Meta `path:"/platform/shipments/{id}/handover" method:"put" tags:"物流" summary:"登记工厂交件" dc:"平台记录工厂确认交件，实际发货状态仍以顺丰揽收事实为准。" permission:"l3dp:logistics:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"物流单主键" eg:"1"`
}

// HandoverRes acknowledges an idempotent factory handoff fact.
type HandoverRes struct{}
