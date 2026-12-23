// This file declares authenticated read-only preview representations without exposing original storage paths.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PreviewReq requires current-customer ownership before reading a ready model's original archive.
type PreviewReq struct {
	g.Meta `path:"/customer/models/{id}/preview" method:"get" tags:"打印模型" summary:"预览本人模型" dc:"只读流式返回本人已解析模型的STL/STP/STEP归档原件，由客户端渲染，不在服务端生成或缓存显示网格。原件最多100MiB，STL最多200万面，STEP/STP由客户端控制显示网格复杂度。每节点最多同时64路、每位查看者2路，超出返回L3DP_PREVIEW_BUSY。不改模型状态、计数或计价。响应通过X-L3DP-Preview-Format声明真实扩展名stl、stp或step，ETag为双引号包裹的原件SHA-256小写十六进制摘要。仅在本人授权及预览条件通过且If-None-Match精确匹配该单个标签时返回304空响应，否则成功时返回200和原件。STL按毫米显示，STEP/STP由客户端根据源单位归一为毫米；报价仍以服务端原始度量结果为准。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"本人模型业务主键" eg:"1"`
}

// PreviewRes writes a bounded binary body directly; rejected requests retain the structured host error response.
type PreviewRes struct{}

// PlatformPreviewReq uses customer-management visibility and the official permission middleware for all-customer inspection.
type PlatformPreviewReq struct {
	g.Meta `path:"/platform/models/{id}/preview" method:"get" tags:"打印模型" summary:"预览客户模型" dc:"在平台客户管理权限和数据范围内只读流式返回任一已解析模型的STL/STP/STEP归档原件，由客户端渲染，不在服务端生成或缓存显示网格。原件最多100MiB，STL最多200万面，STEP/STP由客户端控制显示网格复杂度。与客户预览共用每节点64路、每位查看者2路的流式并发上限。不暴露原件路径，正文为二进制，X-L3DP-Preview-Format声明真实扩展名stl、stp或step。STL按毫米显示，STEP/STP由客户端根据源单位归一为毫米；报价仍以服务端原始度量结果为准。" permission:"l3dp:customers:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"模型业务主键" eg:"1"`
}

// PlatformPreviewRes writes the same bounded representation after platform authorization.
type PlatformPreviewRes struct{}
