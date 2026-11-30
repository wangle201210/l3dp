// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// OrderEvent is the golang structure for table order_event.
type OrderEvent struct {
	Id         int64      `json:"id"         orm:"id"          description:"业务主键，自增；插入时不指定"`
	OrderId    int64      `json:"orderId"    orm:"order_id"    description:"订单"`
	EventKey   string     `json:"eventKey"   orm:"event_key"   description:"事件业务防重键，不使用自由说明充当动作类型"`
	EventType  string     `json:"eventType"  orm:"event_type"  description:"事件动作字典值"`
	FromStatus string     `json:"fromStatus" orm:"from_status" description:"事件前商业状态"`
	ToStatus   string     `json:"toStatus"   orm:"to_status"   description:"事件后商业状态"`
	ActorType  string     `json:"actorType"  orm:"actor_type"  description:"customer、operator、system"`
	CustomerId int64      `json:"customerId" orm:"customer_id" description:"客户动作时的客户"`
	OperatorId string     `json:"operatorId" orm:"operator_id" description:"管理动作时的宿主用户域标识"`
	Note       string     `json:"note"       orm:"note"        description:"人可读说明"`
	Detail     string     `json:"detail"     orm:"detail"      description:"事件附加快照，不保存支付密钥"`
	CreatedAt  *time.Time `json:"createdAt"  orm:"created_at"  description:"创建时间，由GoFrame维护"`
}
