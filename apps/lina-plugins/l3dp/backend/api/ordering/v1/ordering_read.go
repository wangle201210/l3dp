// This file exposes operator-only unread existence and explicit observed-version read cursors; GET details remain side-effect free.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PlatformUnreadReq checks the current platform operator's complete authorized order scope.
type PlatformUnreadReq struct {
	g.Meta `path:"/platform/orders/unread" method:"get" tags:"打印订单" summary:"订单未读红点" dc:"只返回当前平台账号可见订单是否有未阅客户动作，不读取消息中心。" permission:"l3dp:orders:read"`
}

// PlatformUnreadRes contains only the current account's scoped boolean.
type PlatformUnreadRes struct {
	HasUnread bool `json:"hasUnread" dc:"当前账号是否有未阅客户订单动作" eg:"true"`
}

// MerchantUnreadReq checks the current merchant account's own store order scope.
type MerchantUnreadReq struct {
	g.Meta `path:"/shop/orders/unread" method:"get" tags:"打印订单" summary:"本店订单未读红点" dc:"只检查当前商户有效映射对应的本店订单，拒绝平台及客户身份。" permission:"l3dp:shop:view"`
}

// MerchantUnreadRes contains only the current account's scoped boolean.
type MerchantUnreadRes struct {
	HasUnread bool `json:"hasUnread" dc:"当前账号本店是否有未阅客户订单动作" eg:"true"`
}

// PlatformReadReq marks only a version already shown to the current platform account.
type PlatformReadReq struct {
	g.Meta          `path:"/platform/orders/{id}/read" method:"put" tags:"打印订单" summary:"标记订单已阅" dc:"按详情实际展示的客户动作版本推进本人游标；旧请求不吞掉新动作，不接受未来版本，不改变商业版本。" permission:"l3dp:orders:read"`
	ID              int64 `json:"id" in:"path" v:"required|min:1" dc:"当前可见订单主键" eg:"1"`
	ActivityVersion int64 `json:"activityVersion" v:"min:0" dc:"详情实际已展示的customerActivityVersion，不能超过服务端现值" eg:"1"`
}

// PlatformReadRes acknowledges the current account's idempotent cursor advance.
type PlatformReadRes struct{}

// MerchantReadReq marks an observed version only for the current member's own store.
type MerchantReadReq struct {
	g.Meta          `path:"/shop/orders/{id}/read" method:"put" tags:"打印订单" summary:"标记本店订单已阅" dc:"仅有效本店成员可按已展示版本推进本人游标，不替其他成员标读，GET详情不写入。" permission:"l3dp:shop:view"`
	ID              int64 `json:"id" in:"path" v:"required|min:1" dc:"当前本店可见订单主键" eg:"1"`
	ActivityVersion int64 `json:"activityVersion" v:"min:0" dc:"详情实际已展示的customerActivityVersion，不能超过服务端现值" eg:"1"`
}

// MerchantReadRes acknowledges only this member's idempotent cursor advance.
type MerchantReadRes struct{}
