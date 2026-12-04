// This file declares bounded platform model inspection and explicit manual reparse requests.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// PlatformListReq requires customer-management permission and whole-platform business scope.
type PlatformListReq struct {
	g.Meta   `path:"/platform/customers/{id}/models" method:"get" tags:"打印模型" summary:"查询客户模型解析" dc:"分页检查指定客户的模型解析状态、文件失败次数和下次重试时刻；仅平台数据范围可见，不返回私有原件路径。" permission:"l3dp:customers:read"`
	ID       int64 `json:"id" in:"path" v:"required|min:1" dc:"客户业务主键" eg:"1"`
	Page     int   `json:"page" d:"1" v:"min:1" dc:"页码，默认1" eg:"1"`
	PageSize int   `json:"pageSize" d:"20" v:"between:1,100" dc:"每页数量，默认20、最多100" eg:"20"`
}

// PlatformListRes returns safe model recovery controls.
type PlatformListRes struct{ modeling.PlatformPage }

// ReparseReq requires the last-read parsing version so competing operators cannot reset a new claim.
type ReparseReq struct {
	g.Meta  `path:"/platform/models/{id}/reparse" method:"post" tags:"打印模型" summary:"重新解析模型" dc:"重置失败或平台故障退避中的模型并立即提交解析；解析中、已完成及已关联订单的模型拒绝，原件和成交快照不变。" permission:"l3dp:orders:review"`
	ID      int64 `json:"id" in:"path" v:"required|min:1" dc:"模型业务主键" eg:"1"`
	Version int   `json:"version" v:"min:0" dc:"上次读取的模型版本，过期版本返回冲突" eg:"2"`
}

// ReparseRes acknowledges durable task admission; it does not imply parsing has succeeded.
type ReparseRes struct{}
