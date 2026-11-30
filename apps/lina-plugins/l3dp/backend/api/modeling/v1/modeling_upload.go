// This file exposes a registered customer's upload through the official file center without granting file-management permissions.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// UploadReq accepts one multipart file; ownership and byte counts come from the authenticated host and actual stream.
type UploadReq struct {
	g.Meta `path:"/customer/files" method:"post" mime:"multipart/form-data" tags:"模型" summary:"上传模型文件" dc:"已确认注册的普通用户上传一个multipart字段file；仅stl、stp、step、obj、3mf，实际内容最大500MiB（524288000字节）。不接受上传人、租户、对象路径或客户端模型指标。"`
}

// UploadRes returns the official file reference and actual byte count, without a public storage URL.
type UploadRes struct{ modeling.UploadedFile }
