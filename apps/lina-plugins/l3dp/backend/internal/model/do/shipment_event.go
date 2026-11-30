// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// ShipmentEvent is the golang structure of table plugin_l3dp_shipment_event for DAO operations like Where/Data.
type ShipmentEvent struct {
	g.Meta         `orm:"table:plugin_l3dp_shipment_event, do:true"`
	Id             any        // 业务主键，自增；插入时不指定
	ShipmentId     any        // 寄件记录
	Source         any        // 物流事件来源，首期sf
	SourceEventKey any        // 第三方事件ID或稳定报文指纹
	EventType      any        // accepted、picked_up、in_transit、delivered、exception等字典值
	EventAt        *time.Time // 第三方事件实际发生时间
	Description    any        // 轨迹描述
	Payload        any        // 必要原始数据，敏感字段脱敏
	CreatedAt      *time.Time // 创建时间，由GoFrame维护
}
