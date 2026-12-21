// This file declares the dedicated image upload and fixed-current-publication binary routes.

package v1

import "github.com/gogf/gf/v2/frame/g"

// UploadReq accepts one image under explicit platform write permission, independently from generic file-manager grants.
type UploadReq struct {
	g.Meta `path:"/platform/account-manager/qrcode" method:"post" mime:"multipart/form-data" tags:"客户经理" summary:"上传客户经理二维码" dc:"单个multipart字段file，实际最多5MiB，仅PNG/JPEG/WebP且校验尺寸像素；返回候选文件标识，保存联系卡后才向客户发布。" permission:"l3dp:account-manager:write"`
}

// UploadRes contains only the private candidate identifier.
type UploadRes struct {
	FileID string `json:"fileId" dc:"私有图片标识，保存联系卡时传qrcodeFileId；未保存前不向客户发布" eg:"a13da88e50c046f0bb6a30ad5989a186"`
}

// PlatformQRReq reads only the image selected by the current saved global document.
type PlatformQRReq struct {
	g.Meta `path:"/platform/account-manager/qrcode" method:"get" mime:"image/png,image/jpeg,image/webp" tags:"客户经理" summary:"查看已保存二维码" dc:"平台读取当前已保存联系卡的安全图片；不接受任意文件ID，缺图返回标准业务错误。" permission:"l3dp:account-manager:read"`
}

// PlatformQRRes is binary on success and retains structured business errors on failure.
type PlatformQRRes struct{}

// CustomerQRReq exposes only the current published image after ordinary customer authorization.
type CustomerQRReq struct {
	g.Meta `path:"/customer/account-manager/qrcode" method:"get" mime:"image/png,image/jpeg,image/webp" tags:"客户经理" summary:"客户经理联系二维码" dc:"普通登录客户读取当前联系卡已发布PNG/JPEG/WebP，不接收文件ID或路径，未配置返回标准业务错误。"`
}

// CustomerQRRes is binary on success and never exposes internal storage metadata.
type CustomerQRRes struct{}
