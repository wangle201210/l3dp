// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// TicketRead is the golang structure of table plugin_l3dp_ticket_read for DAO operations like Where/Data.
type TicketRead struct {
	g.Meta        `orm:"table:plugin_l3dp_ticket_read, do:true"`
	Id            any        // 自增主键
	UserId        any        // 宿主账号标识
	TicketId      any        // 客服工单
	SeenMessageId any        // 当前账号已看到的最新客户消息编号
	CreatedAt     *time.Time // 创建时间，由GoFrame维护
	UpdatedAt     *time.Time // 更新时间，由GoFrame维护
}
