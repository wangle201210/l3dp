// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// OrderEvent is the golang structure of table plugin_l3dp_order_event for DAO operations like Where/Data.
type OrderEvent struct {
	g.Meta     `orm:"table:plugin_l3dp_order_event, do:true"`
	Id         any        // 业务主键，自增；插入时不指定
	OrderId    any        // 订单
	EventKey   any        // 事件业务防重键，不使用自由说明充当动作类型
	EventType  any        // 事件动作字典值
	FromStatus any        // 事件前商业状态
	ToStatus   any        // 事件后商业状态
	ActorType  any        // customer、operator、system
	CustomerId any        // 客户动作时的客户
	OperatorId any        // 管理动作时的宿主用户域标识
	Note       any        // 人可读说明
	Detail     any        // 事件附加快照，不保存支付密钥
	CreatedAt  *time.Time // 创建时间，由GoFrame维护
}
