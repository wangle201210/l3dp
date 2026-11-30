// This file declares typed catalog routes; authorization is enforced by host middleware and business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// FactoryListReq queries a bounded platform catalog page.
type FactoryListReq struct {
	g.Meta   `path:"/platform/factories" method:"get" tags:"打印资料" summary:"查询工厂" dc:"查询工厂，受宿主权限和本业务数据范围约束。" permission:"l3dp:factories:read"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int    `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量" eg:"20"`
	Keyword  string `json:"keyword" dc:"名称关键词" eg:"打印"`
	Status   string `json:"status" dc:"active启用、disabled停用，省略不过滤" eg:"active"`
}

// FactoryListRes returns assembled rows and total.
type FactoryListRes struct{ catalog.Page[catalog.Factory] }

// FactoryCreateReq creates master data without accepting internal audit fields.
type FactoryCreateReq struct {
	g.Meta `path:"/platform/factories" method:"post" tags:"打印资料" summary:"新增工厂" dc:"新增工厂，受宿主权限和本业务数据范围约束。" permission:"l3dp:factories:write"`
	catalog.FactoryInput
}

// FactoryCreateRes identifies the new record.
type FactoryCreateRes struct {
	ID int64 `json:"id" dc:"业务主键" eg:"1"`
}

// FactoryUpdateReq updates only one authorized record.
type FactoryUpdateReq struct {
	g.Meta `path:"/platform/factories/{id}" method:"put" tags:"打印资料" summary:"修改工厂" dc:"修改工厂，受宿主权限和本业务数据范围约束。" permission:"l3dp:factories:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
	catalog.FactoryInput
}

// FactoryUpdateRes acknowledges the update.
type FactoryUpdateRes struct{}

// FactoryDeleteReq soft-deletes master data without erasing historical orders.
type FactoryDeleteReq struct {
	g.Meta `path:"/platform/factories/{id}" method:"delete" tags:"打印资料" summary:"删除工厂" dc:"删除工厂，受宿主权限和本业务数据范围约束。" permission:"l3dp:factories:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"业务主键" eg:"1"`
}

// FactoryDeleteRes acknowledges soft deletion.
type FactoryDeleteRes struct{}
