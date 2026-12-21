// This file defines a platform-only estimate, independent from carrier shipment facts.

package v1

import "github.com/gogf/gf/v2/frame/g"

// ExpectedShipmentReq updates a single unshipped order, with an explicit zero to remove the estimate.
type ExpectedShipmentReq struct {
	g.Meta         `path:"/platform/orders/{id}/expected-shipment" method:"put" tags:"打印订单" summary:"设置预计发货时间" dc:"仅平台可修改未发货有效订单的预计发货截止时间，已发货或状态、版本变化时拒绝。不会预约取件或变更订单状态。" permission:"l3dp:orders:write"`
	ID             int64 `json:"id" in:"path" v:"required|min:1" dc:"打印订单主键" eg:"42"`
	Version        int   `json:"version" v:"min:0" dc:"必填，订单当前版本，初始为0" eg:"1"`
	ExpectedShipAt int64 `json:"expectedShipAt" v:"min:0" dc:"必填，预计发货截止时间，Unix timestamp in milliseconds，须为未来整分钟，0表示清空" eg:"1798297200000"`
}

// ExpectedShipmentRes acknowledges the update. Reload the detail for the current order version.
type ExpectedShipmentRes struct{}
