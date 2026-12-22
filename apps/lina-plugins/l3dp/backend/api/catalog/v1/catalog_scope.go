// This file declares typed catalog routes; authorization is enforced by host middleware and business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// MyShopReq reads only the authenticated shop mapping.
type MyShopReq struct {
	g.Meta `path:"/shop" method:"get" tags:"商户" summary:"本店信息" dc:"查询当前账号映射的商户，不接受客户端商户标识。" permission:"l3dp:shop:view"`
}

// MyShopRes contains the stable business projection.
type MyShopRes struct{ catalog.Shop }

// MembersReq lists one shop's host-user scope mappings.
type MembersReq struct {
	g.Meta   `path:"/platform/shops/{id}/members" method:"get" tags:"商户" summary:"商户账号" dc:"分页查看本商户的宿主账号范围映射。" permission:"l3dp:shops:read"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"商户主键" eg:"1"`
	Page     int   `json:"page" d:"1" dc:"页码" eg:"1"`
	PageSize int   `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
}

// MembersRes returns only account mappings, never credentials.
type MembersRes struct{ catalog.Page[catalog.Member] }

// MemberPutReq creates or updates a scope relation, without creating host users or roles.
type MemberPutReq struct {
	g.Meta `path:"/platform/shops/{id}/members" method:"put" tags:"商户" summary:"关联商户账号" dc:"关联已有且宿主可见的用户账号，不能覆盖其他商户映射。" permission:"l3dp:shops:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"商户主键" eg:"1"`
	catalog.MemberInput
}

// MemberPutRes acknowledges the scope change.
type MemberPutRes struct{}

// CustomersReq lists customer business profiles.
type CustomersReq struct {
	g.Meta   `path:"/platform/customers" method:"get" tags:"客户" summary:"客户归属列表" dc:"分页查询客户及永久商户归属，不暴露认证存储。" permission:"l3dp:customers:read"`
	Page     int    `json:"page" d:"1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	Keyword  string `json:"keyword" dc:"宿主用户域标识关键词" eg:"1"`
}

// CustomersRes contains a bounded business profile page.
type CustomersRes struct{ catalog.Page[catalog.Customer] }

// BindReq binds the current customer before registration or returns their permanent attribution.
type BindReq struct {
	g.Meta   `path:"/customer/shop" method:"put" tags:"客户" summary:"首次扫码绑定商户" dc:"仅确认打印业务注册前可首次绑定有效商户。已绑定时返回原商户；已注册的平台直客扫码仍返回本人，商户主键和绑定时间均为0。"`
	ShopCode string `json:"shopCode" v:"required|length:1,32" dc:"扫描获得的商户业务编码" eg:"SHOP001"`
}

// BindRes returns the actual permanent attribution.
type BindRes struct{ catalog.PublicCustomer }

// PublicMaterialsReq exposes only enabled material choices to authenticated customers.
type PublicMaterialsReq struct {
	g.Meta   `path:"/materials" method:"get" tags:"客户" summary:"材料目录" dc:"只返回可下单材料，不接受启停状态绕过。"`
	Page     int    `json:"page" d:"1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"页大小" eg:"20"`
	Keyword  string `json:"keyword" dc:"材料名称关键词" eg:"PLA"`
}

// PublicMaterialsRes returns current material configuration.
type PublicMaterialsRes struct{ catalog.Page[catalog.Material] }
