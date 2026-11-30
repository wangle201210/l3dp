// This file declares governed settlement routes with business-owned, millisecond timestamp projections.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/finance"
)

// GenerateReq describes 生成商户周结.
type GenerateReq struct {
	g.Meta      `path:"/platform/settlements" method:"post" tags:"商户结算" summary:"生成商户周结" dc:"生成商户周结，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:finance:write"`
	ShopID      int64  `json:"shopId" v:"required|min:1" dc:"商户主键" eg:"1"`
	PeriodStart string `json:"periodStart" dc:"周期开始date-only日期YYYY-MM-DD，省略为上一已结束自然周" eg:"2026-11-23"`
}

// GenerateRes returns the governed result.
type GenerateRes struct{ service.Statement }

// PlatformListReq describes 平台结算列表.
type PlatformListReq struct {
	g.Meta   `path:"/platform/settlements" method:"get" tags:"商户结算" summary:"平台结算列表" dc:"平台结算列表，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:finance:read"`
	Page     int `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
}

// PlatformListRes returns the governed result.
type PlatformListRes struct{ service.Page }

// PlatformDetailReq describes 平台结算明细.
type PlatformDetailReq struct {
	g.Meta   `path:"/platform/settlements/{id}" method:"get" tags:"商户结算" summary:"平台结算明细" dc:"平台结算明细，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:finance:read"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"结算单主键" eg:"1"`
	Page     int   `json:"page" d:"1" v:"min:1" dc:"明细页码" eg:"1"`
	PageSize int   `json:"pageSize" d:"20" v:"between:1,100" dc:"明细页大小" eg:"20"`
}

// PlatformDetailRes returns the governed result.
type PlatformDetailRes struct{ service.Detail }

// MarkPaidReq describes 登记实际打款.
type MarkPaidReq struct {
	g.Meta           `path:"/platform/settlements/{id}/payment" method:"put" tags:"商户结算" summary:"登记实际打款" dc:"登记实际打款，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:finance:pay"`
	ID               int64  `json:"id" in:"path" v:"required|min:1" dc:"结算单主键" eg:"1"`
	Version          int    `json:"version" v:"min:0" dc:"当前结算单版本" eg:"0"`
	PaymentReference string `json:"paymentReference" v:"required|length:1,128" dc:"实际打款流水或凭证引用，不接受改金额" eg:"BANK20261130001"`
}

// MarkPaidRes returns the governed result.
type MarkPaidRes struct{}
