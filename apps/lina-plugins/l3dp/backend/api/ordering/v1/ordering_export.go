// This file defines shared GET order filters and the bounded binary CSV export contract.

package v1

import "github.com/gogf/gf/v2/frame/g"

// OrderFilters is shared by list and export; all filters intersect the server-selected customer/merchant/platform scope.
type OrderFilters struct {
	Status       string   `json:"status" dc:"状态筛选，省略不过滤；pending_painting待上色报价、pending_payment待付、pending_review待审、pending_production待生产、producing生产中、pending_shipment待发货、shipped已发货、completed已完成、cancelled已取消、expired已失效、refunding退款中、refunded已退款" eg:"pending_review"`
	Keyword      string   `json:"keyword" v:"length:0,128" dc:"订单号关键词，省略不过滤" eg:"O"`
	ShopID       int64    `json:"shopId" v:"min:0" dc:"归属商户主键筛选，0或省略不过滤，始终与会话范围取交集" eg:"1"`
	CustomerID   int64    `json:"customerId" v:"min:0" dc:"客户主键筛选，0或省略不过滤，始终与会话范围取交集" eg:"1"`
	FactoryID    int64    `json:"factoryId" v:"min:0" dc:"承接工厂主键筛选，0或省略不过滤" eg:"1"`
	CreatedFrom  int64    `json:"createdFrom" v:"min:0" dc:"下单开始时间，Unix timestamp in milliseconds，含此时刻；0或省略不过滤" eg:"1795996800000"`
	CreatedTo    int64    `json:"createdTo" v:"min:0" dc:"下单结束时间，Unix timestamp in milliseconds，不含此时刻；0或省略不过滤" eg:"1796083200000"`
	ProcessCodes []string `json:"processCodes" dc:"成交工艺快照筛选，匹配任一编码；GET使用processCodes[]=fdm数组，最多20项，省略不过滤" eg:"[\"fdm\"]"`
}

// ExportReq exports the same visible filtered order set once; more than 10000 orders are rejected without truncation.
type ExportReq struct {
	g.Meta `path:"/platform/orders/export" method:"get" tags:"打印订单" summary:"导出筛选订单" dc:"按当前角色及筛选条件一次导出最多10000条订单CSV，包含成交生产摘要及精确金额，不包含收件人电话地址；超限要求缩小筛选。" permission:"l3dp:orders:export"`
	OrderFilters
}

// ExportRes declares the binary response so API clients do not decode CSV as the host JSON envelope.
type ExportRes struct {
	g.Meta `mime:"text/csv"`
}
