// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// OrderRead is the golang structure of table plugin_l3dp_order_read for DAO operations like Where/Data.
type OrderRead struct {
	g.Meta      `orm:"table:plugin_l3dp_order_read, do:true"`
	Id          any        // 业务主键，自增；插入时不指定
	UserId      any        // 官方用户域标识；无宿主内部表关联
	OrderId     any        // 本账号曾查看的订单主键；读取前仍校验当前订单权限
	SeenVersion any        // 本人实际已展示的客户动作版本，只允许单调推进
	CreatedAt   *time.Time // 创建时间，由GoFrame维护
	UpdatedAt   *time.Time // 更新时间，由GoFrame维护
}
