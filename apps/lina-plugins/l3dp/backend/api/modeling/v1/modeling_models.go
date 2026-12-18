// This file declares customer-owned model registration and bounded geometry read routes.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// RegisterReq refers to an owned model or existing host file, never arbitrary object paths.
type RegisterReq struct {
	g.Meta `path:"/customer/models" method:"post" tags:"打印模型" summary:"登记上传模型" dc:"读取本人已上传的模型，或从本人可见的文件中心文件登记。"`
	FileID string `json:"fileId" v:"required|length:1,64" dc:"本人上传返回的模型文件标识或本人文件中心标识" eg:"1"`
}

// RegisterRes contains the idempotently registered customer model.
type RegisterRes struct{ modeling.Model }

// ListReq queries only the authenticated customer's model records.
type ListReq struct {
	g.Meta   `path:"/customer/models" method:"get" tags:"打印模型" summary:"模型列表" dc:"分页返回本人模型及解析状态，不返回私有存储路径。"`
	Page     int     `json:"page" d:"1" v:"min:1" dc:"页码" eg:"1"`
	PageSize int     `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量，最大100" eg:"20"`
	IDs      []int64 `json:"ids" dc:"可选，按本人模型ID筛选，使用ids[]=1&ids[]=2；最多100项，超限或非正数拒绝，省略时返回近期模型" eg:"[1,2]"`
}

// ListRes returns one bounded projection page.
type ListRes struct{ modeling.Page }

// GetReq checks model ownership in the database query before returning geometry.
type GetReq struct {
	g.Meta `path:"/customer/models/{id}" method:"get" tags:"打印模型" summary:"模型解析详情" dc:"查询本人模型的真实解析结果和失败状态，其他客户模型统一不可见。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"模型主键" eg:"1"`
}

// GetRes exposes normalized decimal geometry and Unix millisecond timestamps.
type GetRes struct{ modeling.Model }

// DeleteReq targets one owned model at the version displayed to the customer.
type DeleteReq struct {
	g.Meta  `path:"/customer/models/{id}" method:"delete" tags:"打印模型" summary:"删除本人模型" dc:"仅限本人，校验最后读取的模型版本，保留历史订单和成交快照。"`
	ID      int64 `json:"id" in:"path" v:"required|min:1" dc:"本人模型主键" eg:"1"`
	Version *int  `json:"version" in:"query" v:"required|min:0" dc:"当前模型版本，旧版请求拒绝执行" eg:"2"`
}

// DeleteRes acknowledges successful removal from the customer's models.
type DeleteRes struct{}
