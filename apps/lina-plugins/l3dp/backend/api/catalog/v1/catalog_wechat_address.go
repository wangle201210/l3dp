// This file declares a customer-only request for a short-lived WeChat JS-SDK page signature.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// WechatAddressSignatureReq keeps the original page query out of request URLs and access logs.
type WechatAddressSignatureReq struct {
	g.Meta  `path:"/customer/wechat/address-signatures" method:"post" tags:"地址" summary:"生成微信地址选择签名" dc:"仅已登录普通客户可为本站H5入口生成一次微信JS-SDK配置，不读取或保存任何收货地址。"`
	PageURL string `json:"pageUrl" v:"required|length:1,4096" dc:"本站H5入口的完整原始地址，包含查询串，不含井号及后续内容" eg:"https://print.example.com/x/l3dp/h5"`
}

// WechatAddressSignatureRes never contains a JS ticket or application secret.
type WechatAddressSignatureRes struct {
	integration.WechatAddressConfig
}
