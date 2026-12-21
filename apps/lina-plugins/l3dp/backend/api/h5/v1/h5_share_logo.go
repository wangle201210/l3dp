// The public share thumbnail is independent of the current client bundle version.
package v1

import "github.com/gogf/gf/v2/frame/g"

// ShareLogoReq serves only the built-in platform logo.
type ShareLogoReq struct {
	g.Meta `path:"/h5-share.png" method:"get" tags:"客户网页" summary:"微信分享缩略图" dc:"公开返回白底方形的闪立造标志，不读取用户文件或请求参数。" mime:"image/png"`
}

// ShareLogoRes is an inline PNG, never a JSON envelope.
type ShareLogoRes struct {
	g.Meta `mime:"image/png"`
}
