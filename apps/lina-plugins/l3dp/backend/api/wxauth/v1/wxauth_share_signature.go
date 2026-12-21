// This file exposes only the public JS-SDK parameters for sharing the configured H5 entry.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// ShareSignatureReq receives the original fragment-free page URL in the JSON request body.
type ShareSignatureReq struct {
	g.Meta  `path:"/auth/wechat/share-signatures" method:"post" tags:"微信" summary:"获取微信分享签名" dc:"允许未登录访客为本站固定 H5 页面申请微信 JS-SDK 签名。不接受其他域名、路径或跳转目标，不返回微信票据。"`
	PageURL string `json:"pageUrl" v:"required|length:1,4096" dc:"当前本站 H5 入口的完整地址，保留原始查询串，不含井号和片段，最多4096字节" eg:"https://print.example.com/x/l3dp/h5?shopCode=SHOP_001"`
}

// ShareSignatureRes reuses the same public configuration as the address picker.
type ShareSignatureRes struct {
	integration.WechatAddressConfig
}
