// This file declares binary model review with the same official permission metadata and business data scope as order reads.

package v1

import "github.com/gogf/gf/v2/frame/g"

// ReviewModelReq identifies a real item in a platform-visible order, never a file-center ID or storage key.
type ReviewModelReq struct {
	g.Meta `path:"/platform/orders/{id}/items/{itemId}/model" method:"get" tags:"打印订单" summary:"下载审图原件" dc:"校验平台订单权限及明细归属，读取不可变归档；客户删除文件中心原件后仍可审图。返回二进制内容。" permission:"l3dp:orders:read"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"平台可见订单主键" eg:"1"`
	ItemID int64 `json:"itemId" in:"path" v:"required|min:1" dc:"该订单的明细主键" eg:"1"`
}

// ReviewModelRes has a streamed body owned by the controller, without a JSON envelope.
type ReviewModelRes struct{}
