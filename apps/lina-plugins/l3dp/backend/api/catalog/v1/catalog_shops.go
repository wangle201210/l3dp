// This file declares typed catalog routes; authorization is enforced by host middleware and business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// ShopListReq queries a bounded platform catalog page.
type ShopListReq struct {
	g.Meta   `path:"/platform/shops" method:"get" tags:"打印资料" summary:"查询商户" dc:"查询商户，受宿主权限和本业务数据范围约束。" permission:"l3dp:shops:read"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量" eg:"20"`
	Keyword  string `json:"keyword" dc:"名称关键词" eg:"打印"`
	Status   string `json:"status" dc:"active启用、disabled停用，省略不过滤" eg:"active"`
}

// ShopListRes returns assembled rows and total.
type ShopListRes struct{ catalog.Page[catalog.Shop] }

// ShopCreateReq creates master data without accepting internal audit fields.
type ShopCreateReq struct {
	g.Meta `path:"/platform/shops" method:"post" tags:"打印资料" summary:"新增商户" dc:"新增商户，受宿主权限和本业务数据范围约束。" permission:"l3dp:shops:write"`
	catalog.ShopInput
}

// ShopCreateRes identifies the new record.
type ShopCreateRes struct {
	ID int64 `json:"id" dc:"业务主键" eg:"1"`
}

// ShopUpdateReq updates only one authorized record.
type ShopUpdateReq struct {
	g.Meta `path:"/platform/shops/{id}" method:"put" tags:"打印资料" summary:"修改商户" dc:"修改商户，受宿主权限和本业务数据范围约束。" permission:"l3dp:shops:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
	catalog.ShopInput
}

// ShopUpdateRes acknowledges the update.
type ShopUpdateRes struct{}

// ShopDeleteReq soft-deletes master data without erasing historical orders.
type ShopDeleteReq struct {
	g.Meta `path:"/platform/shops/{id}" method:"delete" tags:"打印资料" summary:"删除商户" dc:"删除商户，受宿主权限和本业务数据范围约束。" permission:"l3dp:shops:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
}

// ShopDeleteRes acknowledges soft deletion.
type ShopDeleteRes struct{}
