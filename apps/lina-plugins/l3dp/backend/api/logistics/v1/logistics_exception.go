// This file defines an audited, platform-only decision for an undelivered reprint parcel.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/logistics"
)

// ReprintExceptionReq targets one previously picked-up replacement by its original shipment ID.
type ReprintExceptionReq struct {
	g.Meta `path:"/platform/shipments/{id}/reprint-exception" method:"put" tags:"物流" summary:"处理补寄异常" dc:"平台核实补印件丢失或退回后，登记原因并选择重新预约或关闭工单。仅适用于已揽收未签收的补印件。待重寄且尚未新预约时也可结案。同时需要客服读写权限。" permission:"l3dp:logistics:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"异常补印运单主键" eg:"8"`
	service.ExceptionInput
}

// ReprintExceptionRes confirms local disposition only, never a new carrier booking.
type ReprintExceptionRes struct{}
