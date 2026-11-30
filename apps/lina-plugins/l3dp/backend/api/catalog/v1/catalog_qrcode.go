// This file declares shop-code resources through official permission metadata, including binary merchant reads.

package v1

import "github.com/gogf/gf/v2/frame/g"

// QRCodeCreateReq generates a real code for one platform-visible shop.
type QRCodeCreateReq struct {
	g.Meta `path:"/platform/shops/{id}/qrcode" method:"post" tags:"商户" summary:"生成接单码" dc:"平台为有效商户生成微信小程序接单码；无配置时明确不可用，不生成占位码。" permission:"l3dp:shops:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"商户主键" eg:"1"`
}

// QRCodeCreateRes acknowledges the official code publication.
type QRCodeCreateRes struct{}

// QRCodeGetReq reads the current mapped merchant's code without accepting another shop ID.
type QRCodeGetReq struct {
	g.Meta `path:"/shop/qrcode" method:"get" tags:"商户" summary:"查看接单码" dc:"读取当前有效商户映射的已生成接单码；未生成时返回不存在，不泄露平台其他文件。" permission:"l3dp:shop:view"`
}

// QRCodeGetRes has a streamed image body, without a JSON envelope.
type QRCodeGetRes struct{}
