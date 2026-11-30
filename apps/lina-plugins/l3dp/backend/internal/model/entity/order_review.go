// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// OrderReview is the golang structure for table order_review.
type OrderReview struct {
	Id         int64      `json:"id"         orm:"id"          description:"业务主键，自增；插入时不指定"`
	OrderId    int64      `json:"orderId"    orm:"order_id"    description:"已完成订单，一单一评价"`
	CustomerId int64      `json:"customerId" orm:"customer_id" description:"订单所属客户"`
	Score      int        `json:"score"      orm:"score"       description:"评价评分，1至5"`
	Content    string     `json:"content"    orm:"content"     description:"评价内容"`
	Visibility string     `json:"visibility" orm:"visibility"  description:"visible、hidden；不通过删除抹除评价"`
	Reply      string     `json:"reply"      orm:"reply"       description:"平台回复"`
	RepliedBy  string     `json:"repliedBy"  orm:"replied_by"  description:"回复人员宿主用户域标识"`
	RepliedAt  *time.Time `json:"repliedAt"  orm:"replied_at"  description:"回复时刻"`
	CreatedAt  *time.Time `json:"createdAt"  orm:"created_at"  description:"创建时间，由GoFrame维护"`
	UpdatedAt  *time.Time `json:"updatedAt"  orm:"updated_at"  description:"更新时间，由GoFrame维护"`
}
