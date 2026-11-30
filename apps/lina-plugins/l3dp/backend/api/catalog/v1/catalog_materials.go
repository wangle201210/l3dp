// This file declares typed catalog routes; authorization is enforced by host middleware and business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// MaterialListReq queries a bounded platform catalog page.
type MaterialListReq struct {
	g.Meta   `path:"/platform/materials" method:"get" tags:"打印资料" summary:"查询材料" dc:"查询材料，受宿主权限和本业务数据范围约束。" permission:"l3dp:materials:read"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量" eg:"20"`
	Keyword  string `json:"keyword" dc:"名称关键词" eg:"打印"`
	Status   string `json:"status" dc:"active启用、disabled停用，省略不过滤" eg:"active"`
}

// MaterialListRes returns assembled rows and total.
type MaterialListRes struct{ catalog.Page[catalog.Material] }

// MaterialCreateReq creates master data without accepting internal audit fields.
type MaterialCreateReq struct {
	g.Meta `path:"/platform/materials" method:"post" tags:"打印资料" summary:"新增材料" dc:"新增材料，受宿主权限和本业务数据范围约束。" permission:"l3dp:materials:write"`
	catalog.MaterialInput
}

// MaterialCreateRes identifies the new record.
type MaterialCreateRes struct {
	ID int64 `json:"id" dc:"业务主键" eg:"1"`
}

// MaterialUpdateReq updates only one authorized record.
type MaterialUpdateReq struct {
	g.Meta `path:"/platform/materials/{id}" method:"put" tags:"打印资料" summary:"修改材料" dc:"修改材料，受宿主权限和本业务数据范围约束。" permission:"l3dp:materials:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
	catalog.MaterialInput
}

// MaterialUpdateRes acknowledges the update.
type MaterialUpdateRes struct{}

// MaterialDeleteReq soft-deletes master data without erasing historical orders.
type MaterialDeleteReq struct {
	g.Meta `path:"/platform/materials/{id}" method:"delete" tags:"打印资料" summary:"删除材料" dc:"删除材料，受宿主权限和本业务数据范围约束。" permission:"l3dp:materials:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
}

// MaterialDeleteRes acknowledges soft deletion.
type MaterialDeleteRes struct{}
