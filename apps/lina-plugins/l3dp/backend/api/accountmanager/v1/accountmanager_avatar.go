// This file defines fixed avatar routes separated from contact QR codes and generic file access.

package v1

import "github.com/gogf/gf/v2/frame/g"

// UploadAvatarReq stages one validated contact avatar without publishing it.
type UploadAvatarReq struct {
	g.Meta `path:"/platform/account-manager/avatar" method:"post" mime:"multipart/form-data" tags:"客户经理" summary:"上传客户经理头像" dc:"以单个 multipart 字段 file 上传不超过 5 MiB 的 PNG、JPEG 或 WebP 头像，校验实际内容与尺寸，保存联系卡后发布。" permission:"l3dp:account-manager:write"`
}

// UploadAvatarRes exposes an opaque candidate ID for the next update.
type UploadAvatarRes struct {
	FileID string `json:"fileId" dc:"私有头像标识，保存联系卡时传 avatarFileId，不可用作二维码" eg:"1b4ae712d40c43a89c5d3da041470d92"`
}

// PlatformAvatarReq reads only the current saved avatar with platform permission.
type PlatformAvatarReq struct {
	g.Meta `path:"/platform/account-manager/avatar" method:"get" mime:"image/png,image/jpeg,image/webp" tags:"客户经理" summary:"查看已保存头像" dc:"平台读取已保存的客户经理头像，不接受文件标识或路径，未设置时返回业务错误。" permission:"l3dp:account-manager:read"`
}

// PlatformAvatarRes returns verified raster bytes on success.
type PlatformAvatarRes struct{}

// CustomerAvatarReq allows only an ordinary customer to read the published avatar.
type CustomerAvatarReq struct {
	g.Meta `path:"/customer/account-manager/avatar" method:"get" mime:"image/png,image/jpeg,image/webp" tags:"客户经理" summary:"客户经理头像" dc:"普通登录客户读取当前发布的客户经理头像，不接受文件标识或路径，未设置时返回业务错误。"`
}

// CustomerAvatarRes contains no storage metadata.
type CustomerAvatarRes struct{}
