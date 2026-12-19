// This file separates authorized after-sale decisions from ordinary conversation edits.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/support"
)

// PlatformAfterSaleReq applies a single conditional transition to a scoped ticket.
type PlatformAfterSaleReq struct {
	g.Meta `path:"/platform/tickets/{id}/after-sale" method:"put" tags:"打印客服" summary:"审核受损件或完成补印" dc:"平台对本人可处理的工单审核或登记补印完成。不发起退款或新支付。" permission:"l3dp:support:write"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"受损件工单主键" eg:"1"`
	support.Decision
}

// PlatformAfterSaleRes confirms that the reprint decision was persisted.
type PlatformAfterSaleRes struct{}
