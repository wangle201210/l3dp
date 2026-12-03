// This file declares bounded, platform-authorized listing of private received SF waybill PDFs.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/waybills"
)

// ListReq reads files only after the order's platform visibility is checked.
type ListReq struct {
	g.Meta `path:"/platform/orders/{id}/shipment/waybills" method:"get" tags:"物流" summary:"已接收顺丰面单" dc:"分页读取当前可见订单最新物流单的私有PDF面单，最多100项，不返回存储路径。" permission:"l3dp:orders:read"`
	ID     int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	Cursor string `json:"cursor" v:"length:0,2048" dc:"上次响应返回的游标；不传时从第一页开始" eg:""`
	Limit  int    `json:"limit" d:"20" v:"min:1|max:100" dc:"单页数量，默认20，最多100" eg:"20"`
}

// ListRes carries bounded file metadata and an opaque next-page cursor.
type ListRes struct{ service.Page }
