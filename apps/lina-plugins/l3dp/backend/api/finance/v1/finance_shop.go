// This file declares governed settlement routes with business-owned, millisecond timestamp projections.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	service "lina-plugin-l3dp/backend/internal/service/finance"
)

// MerchantListReq describes 本店结算列表.
type MerchantListReq struct {
	g.Meta   `path:"/shop/settlements" method:"get" tags:"商户结算" summary:"本店结算列表" dc:"本店结算列表，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:shop:view"`
	Page     int `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
}

// MerchantListRes returns the governed result.
type MerchantListRes struct{ service.Page }

// MerchantDetailReq describes 本店结算明细.
type MerchantDetailReq struct {
	g.Meta   `path:"/shop/settlements/{id}" method:"get" tags:"商户结算" summary:"本店结算明细" dc:"本店结算明细，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:shop:view"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"本店结算单主键" eg:"1"`
	Page     int   `json:"page" d:"1" v:"min:1" dc:"明细页码" eg:"1"`
	PageSize int   `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
}

// MerchantDetailRes returns the governed result.
type MerchantDetailRes struct{ service.Detail }

// ConfirmReq describes 本店核对结算.
type ConfirmReq struct {
	g.Meta `path:"/shop/settlements/{id}/confirmation" method:"put" tags:"商户结算" summary:"本店核对结算" dc:"本店核对结算，校验宿主权限和业务归属，金额只能来自已完成订单快照。" permission:"l3dp:shop:view"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"本店结算单主键" eg:"1"`
}

// ConfirmRes returns the governed result.
type ConfirmRes struct{}
