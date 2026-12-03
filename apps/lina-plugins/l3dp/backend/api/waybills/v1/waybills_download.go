// This file defines PDF attachment download using a server-issued opaque file identifier, never a storage path.

package v1

import "github.com/gogf/gf/v2/frame/g"

// DownloadReq protects the file with the owning order's platform read permission and service visibility checks.
type DownloadReq struct {
	g.Meta `path:"/platform/orders/{id}/shipment/waybills/{fileId}" method:"get" tags:"物流" summary:"下载顺丰面单" dc:"先校验订单可见性，再以附件下载其最新物流单的已接收PDF；不接受外部URL或存储路径。" permission:"l3dp:orders:read" mime:"application/pdf"`
	ID     int64  `json:"id" in:"path" v:"required|min:1" dc:"订单主键" eg:"1"`
	FileID string `json:"fileId" in:"path" v:"required|length:64,64" dc:"面单列表返回的64字符十六进制文件标识" eg:"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"`
}

// DownloadRes is empty because a successful response streams a PDF attachment.
type DownloadRes struct{}
