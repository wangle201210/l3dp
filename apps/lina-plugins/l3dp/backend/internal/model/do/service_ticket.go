// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// ServiceTicket is the golang structure of table plugin_l3dp_service_ticket for DAO operations like Where/Data.
type ServiceTicket struct {
	g.Meta                `orm:"table:plugin_l3dp_service_ticket, do:true"`
	Id                    any        // 业务主键，自增；插入时不指定
	TicketNo              any        // 工单号
	CustomerId            any        // 客户
	OrderId               any        // 关联订单，普通咨询可空
	Kind                  any        // consultation、after_sale
	Title                 any        // 问题标题
	Status                any        // open、processing、resolved、closed
	AssignedTo            any        // 受理客服的宿主用户域标识
	Resolution            any        // 处理方案和结果，不执行退款或退货
	ResolvedAt            *time.Time // 解决时间
	ClosedAt              *time.Time // 关闭时间
	CreatedAt             *time.Time // 创建时间，由GoFrame维护
	UpdatedAt             *time.Time // 更新时间，由GoFrame维护
	LastCustomerMessageId any        // 最新客户消息编号，启用前的历史消息不提示
	AfterSaleType         any        // 受损件处理方式，仅补印
	AfterSaleState        any        // 受损件售后进度，独立于普通沟通
	AfterSaleItems        any        // 受损件原成交明细与申请数量
	ApprovedBy            any        // 实际审核人宿主标识
}
