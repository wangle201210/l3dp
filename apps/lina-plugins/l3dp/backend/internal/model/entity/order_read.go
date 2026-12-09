// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// OrderRead is the golang structure for table order_read.
type OrderRead struct {
	Id          int64      `json:"id"          orm:"id"           description:"业务主键，自增；插入时不指定"`
	UserId      string     `json:"userId"      orm:"user_id"      description:"官方用户域标识；无宿主内部表关联"`
	OrderId     int64      `json:"orderId"     orm:"order_id"     description:"本账号曾查看的订单主键；读取前仍校验当前订单权限"`
	SeenVersion int64      `json:"seenVersion" orm:"seen_version" description:"本人实际已展示的客户动作版本，只允许单调推进"`
	CreatedAt   *time.Time `json:"createdAt"   orm:"created_at"   description:"创建时间，由GoFrame维护"`
	UpdatedAt   *time.Time `json:"updatedAt"   orm:"updated_at"   description:"更新时间，由GoFrame维护"`
}
