// This file declares authenticated read-only preview representations without exposing original storage paths.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PreviewReq requires current-customer ownership before reading a ready model's original archive.
type PreviewReq struct {
	g.Meta `path:"/customer/models/{id}/preview" method:"get" tags:"打印模型" summary:"预览本人模型" dc:"只读返回本人已解析模型的真实几何预览，原件最多32MiB且已测网格最多50万面；较大文件仍可在单文件100MiB、整单500MiB范围内上传与计价。网格格式返回受限原件，STEP/STP返回最多20万面的派生STL，不改模型状态、计数或计价。响应通过X-L3DP-Preview-Format声明stl、obj或3mf，正文为二进制。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"本人模型业务主键" eg:"1"`
}

// PreviewRes writes a bounded binary body directly; rejected requests retain the structured host error response.
type PreviewRes struct{}

// PlatformPreviewReq uses customer-management visibility and the official permission middleware for all-customer inspection.
type PlatformPreviewReq struct {
	g.Meta `path:"/platform/models/{id}/preview" method:"get" tags:"打印模型" summary:"预览客户模型" dc:"在平台客户管理权限和数据范围内只读预览任一已解析模型；原件最多32MiB、已测网格最多50万面，STEP/STP派生STL最多20万面。较大文件仍可在单文件100MiB、整单500MiB范围内上传与计价。不暴露原件路径，正文为二进制，格式由X-L3DP-Preview-Format声明。" permission:"l3dp:customers:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"模型业务主键" eg:"1"`
}

// PlatformPreviewRes writes the same bounded representation after platform authorization.
type PlatformPreviewRes struct{}
