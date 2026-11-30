// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// OrderReview is the golang structure of table plugin_l3dp_order_review for DAO operations like Where/Data.
type OrderReview struct {
	g.Meta     `orm:"table:plugin_l3dp_order_review, do:true"`
	Id         any        // 业务主键，自增；插入时不指定
	OrderId    any        // 已完成订单，一单一评价
	CustomerId any        // 订单所属客户
	Score      any        // 评价评分，1至5
	Content    any        // 评价内容
	Visibility any        // visible、hidden；不通过删除抹除评价
	Reply      any        // 平台回复
	RepliedBy  any        // 回复人员宿主用户域标识
	RepliedAt  *time.Time // 回复时刻
	CreatedAt  *time.Time // 创建时间，由GoFrame维护
	UpdatedAt  *time.Time // 更新时间，由GoFrame维护
}
