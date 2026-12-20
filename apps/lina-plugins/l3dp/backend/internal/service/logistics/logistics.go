// Package logistics persists platform-created SF requests and verified pickup/delivery facts without another dispatch subsystem.
package logistics

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// Request accepts package facts and a contracted carrier product, never an arbitrary waybill or recipient.
type Request struct {
	PreviousShipmentID int64           `json:"previousShipmentId" v:"min:0" dc:"补印重新预约须携带该工单上一张已取消或异常结束的运单主键。首次预约与原单寄件省略或传0，过期请求拒绝。" eg:"12"`
	TicketID           int64           `json:"ticketId" v:"min:0" dc:"已完成补印待寄件的工单主键，省略或0只预约原订单" eg:"5"`
	Product            string          `json:"product" dc:"下单已选顺丰产品时可省略，提交时必须一致（2标快、1特快）。无产品快照的历史订单须填写合同产品编码" eg:"2"`
	Package            json.RawMessage `json:"package" dc:"单件包裹申报：weightKg为正数千克字符串，最多3位小数；parcelQty固定1；cargoName为非空货物名称，UTF-8不超过128字节" eg:"{\"weightKg\":\"0.125\",\"parcelQty\":1,\"cargoName\":\"打印模型\"}"`
	PickupStart        int64           `json:"pickupStart" v:"required|min:1" dc:"必填预约取件开始时间，Unix timestamp in milliseconds；必须大于0" eg:"1795996800000"`
	PickupEnd          int64           `json:"pickupEnd" dc:"预约取件结束时间，Unix timestamp in milliseconds；0表示不指定" eg:"1796000400000"`
}

// Shipment exposes only route-visible facts and safe operator diagnostics.
type Shipment struct {
	TicketID     int64  `json:"ticketId,omitempty" dc:"补印工单主键，原单寄件不返回" eg:"5"`
	ID           int64  `json:"id" dc:"业务记录主键" eg:"1"`
	OrderID      int64  `json:"orderId" dc:"所属订单主键" eg:"1"`
	RequestNo    string `json:"requestNo" dc:"顺丰商户请求号；恢复必须复用此号" eg:"L20261130001"`
	Product      string `json:"product" dc:"顺丰合同产品expressType，数字字符串，须由平台配置约定" eg:"1"`
	TrackingNo   string `json:"trackingNo" dc:"顺丰正式运单号，尚未受理时为空" eg:"SF100000000001"`
	Status       string `json:"status" dc:"物流状态：created已创建、unknown待核实、ordered已受理、picked_up已揽收、delivered已签收、cancelled已取消、failed明确未受理、exception补寄异常已处置" eg:"ordered"`
	LastError    string `json:"lastError,omitempty" dc:"仅平台返回最近物流失败诊断；客户和商户响应省略" eg:""`
	PickedUpAt   int64  `json:"pickedUpAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	DeliveredAt  int64  `json:"deliveredAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	HandedOverAt int64  `json:"handedOverAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	Version      int    `json:"version" dc:"乐观锁版本；更新时须原样回传" eg:"0"`
}

// Event projects one carrier fact as a numeric occurrence time.
type Event struct {
	Type        string `json:"type" dc:"已核实的轨迹类型：picked_up揽收、delivered签收、unknown待识别；原承运商码单独保留在服务器事件凭证中" eg:"delivered"`
	At          int64  `json:"at" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	Description string `json:"description" dc:"顺丰物流轨迹说明" eg:"快件已签收"`
}

// Detail returns one visible shipment and its latest bounded route history.
type Detail struct {
	ShippingProduct string   `json:"shippingProduct,omitempty" dc:"原订单的顺丰产品，2标快、1特快，未指定时省略" eg:"2"`
	Shipment        Shipment `json:"shipment" dc:"当前可见订单最新物流单" eg:"{}"`
	Events          []Event  `json:"events" dc:"最新业务事件，最多100条" eg:"[]"`
}

// Service owns commercial correlation while cryptographic and carrier-specific protocol work remains in integration.
type Service interface {
	// Create freezes the authorized order's sender/receiver and respects its purchased delivery product.
	// Reprints must reference the last retired shipment. Only identical terms in the same round reuse a live request.
	// Changed terms require confirmed cancellation first and return a conflict without contacting SF.
	Create(context.Context, int64, Request) (Shipment, error)
	// Get returns only the authorized original delivery, including after a replacement is shipped.
	Get(context.Context, int64, ordering.View) (Detail, error)
	// GetForTicket selects one order's latest booking for an authorized customer or support agent.
	// A zero ticket ID selects the original shipment. Merchants cannot access support shipments.
	GetForTicket(ctx context.Context, orderID, ticketID int64, view ordering.View) (Detail, error)
	// ResolveWaybill matches a carrier-authenticated callback to exactly one local shipment.
	// It is a system-only correlation seam for verified input, never an unauthenticated read API; absent or ambiguous ownership is rejected.
	ResolveWaybill(context.Context, string) (int64, error)
	// Retry queries the original request before attempting create with that same number.
	Retry(context.Context, int64) (Shipment, error)
	// Cancel releases the active request only after authenticated provider cancellation or confirmed nonacceptance.
	Cancel(context.Context, int64) error
	// Handover lets the platform record the factory's actual parcel handoff; it never substitutes for a carrier pickup fact.
	Handover(context.Context, int64) error
	// ReprintException requires platform logistics and support permissions, a matching ticket and the current version.
	// Stale or non-reprint requests fail without touching the commercial order or contacting the carrier.
	ReprintException(ctx context.Context, shipmentID int64, in ExceptionInput) error
	// Apply records only verified carrier projections and never completes an order automatically.
	Apply(context.Context, integration.ShipmentResult) error
	// ProcessPending queries a bounded batch under a 45-second system budget and resends the original request only after explicit provider nonacceptance.
	ProcessPending(context.Context, int) error
}

// serviceImpl shares official scope validation, the ordering read contract and one startup protocol client.
type serviceImpl struct {
	access access.Service
	orders ordering.Service
	remote integration.Service
}

var _ Service = (*serviceImpl)(nil)

// New rejects missing boundaries and never constructs independent auth, storage or queues.
func New(a access.Service, o ordering.Service, r integration.Service) (Service, error) {
	if a == nil || o == nil || r == nil {
		return nil, gerror.New("logistics requires access, orders and protocol client")
	}
	return &serviceImpl{access: a, orders: o, remote: r}, nil
}

// ptrTime converts optional Unix milliseconds to a business timestamp, not an audit field.
func ptrTime(v int64) *time.Time {
	if v <= 0 {
		return nil
	}
	t := time.UnixMilli(v).UTC()
	return &t
}

// ExceptionAction distinguishes reopening booking from closing a verified incident.
type ExceptionAction string

const (
	Rebook     ExceptionAction = "rebook"
	CloseClaim ExceptionAction = "close"
)

// ExceptionInput contains the optimistic concurrency guard and the operator's finding.
type ExceptionInput struct {
	TicketID int64           `json:"ticketId" v:"required|min:1" dc:"原补印工单主键，必须与运单一致" eg:"5"`
	Version  *int            `json:"version" v:"required|min:0" dc:"当前运单版本，刷新后原样提交" eg:"3"`
	Action   ExceptionAction `json:"action" v:"required|in:rebook,close" dc:"rebook结束本次运单后另行预约、close异常关闭工单（含待重寄时改为结案）" eg:"rebook"`
	Reason   string          `json:"reason" v:"required|length:1,500" dc:"核实结果，最多500字，供平台留档，不向客户展示" eg:"顺丰确认丢件，已与客户协商补寄"`
}
