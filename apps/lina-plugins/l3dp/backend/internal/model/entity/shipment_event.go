// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// ShipmentEvent is the golang structure for table shipment_event.
type ShipmentEvent struct {
	Id             int64      `json:"id"             orm:"id"               description:"业务主键，自增；插入时不指定"`
	ShipmentId     int64      `json:"shipmentId"     orm:"shipment_id"      description:"寄件记录"`
	Source         string     `json:"source"         orm:"source"           description:"物流事件来源，首期sf"`
	SourceEventKey string     `json:"sourceEventKey" orm:"source_event_key" description:"第三方事件ID或稳定报文指纹"`
	EventType      string     `json:"eventType"      orm:"event_type"       description:"accepted、picked_up、in_transit、delivered、exception等字典值"`
	EventAt        *time.Time `json:"eventAt"        orm:"event_at"         description:"第三方事件实际发生时间"`
	Description    string     `json:"description"    orm:"description"      description:"轨迹描述"`
	Payload        string     `json:"payload"        orm:"payload"          description:"必要原始数据，敏感字段脱敏"`
	CreatedAt      *time.Time `json:"createdAt"      orm:"created_at"       description:"创建时间，由GoFrame维护"`
}
