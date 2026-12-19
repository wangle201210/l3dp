// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Shipment is the golang structure for table shipment.
type Shipment struct {
	Id               int64      `json:"id"               orm:"id"                description:"业务主键，自增；插入时不指定"`
	OrderId          int64      `json:"orderId"          orm:"order_id"          description:"商业订单"`
	FactoryId        int64      `json:"factoryId"        orm:"factory_id"        description:"本次寄件取件工厂；创建时从订单读取并保存"`
	RequestNo        string     `json:"requestNo"        orm:"request_no"        description:"平台顺丰请求幂等号"`
	AttemptNo        int        `json:"attemptNo"        orm:"attempt_no"        description:"原运单明确取消后的合法重新叫件序号"`
	CarrierProduct   string     `json:"carrierProduct"   orm:"carrier_product"   description:"实际接入的顺丰产品"`
	CarrierOrderNo   string     `json:"carrierOrderNo"   orm:"carrier_order_no"  description:"顺丰受理订单号"`
	TrackingNo       string     `json:"trackingNo"       orm:"tracking_no"       description:"顺丰运单号，由系统获取"`
	SenderSnapshot   string     `json:"senderSnapshot"   orm:"sender_snapshot"   description:"工厂寄件联系人、电话、地址快照"`
	ReceiverSnapshot string     `json:"receiverSnapshot" orm:"receiver_snapshot" description:"客户收件地址快照"`
	PackageSnapshot  string     `json:"packageSnapshot"  orm:"package_snapshot"  description:"件数、包裹参数等请求快照"`
	PickupStartAt    *time.Time `json:"pickupStartAt"    orm:"pickup_start_at"   description:"预约取件开始时间"`
	PickupEndAt      *time.Time `json:"pickupEndAt"      orm:"pickup_end_at"     description:"预约取件结束时间"`
	Status           string     `json:"status"           orm:"status"            description:"created、unknown、ordered、picked_up、delivered、cancelled、failed"`
	HandedOverAt     *time.Time `json:"handedOverAt"     orm:"handed_over_at"    description:"平台记录的工厂交件时刻"`
	PickedUpAt       *time.Time `json:"pickedUpAt"       orm:"picked_up_at"      description:"顺丰确认实际揽收时刻"`
	DeliveredAt      *time.Time `json:"deliveredAt"      orm:"delivered_at"      description:"顺丰确认签收时刻"`
	LastError        string     `json:"lastError"        orm:"last_error"        description:"叫件或轨迹异常说明"`
	NextActionAt     *time.Time `json:"nextActionAt"     orm:"next_action_at"    description:"宿主调度器下次查询或重试的时刻"`
	AttemptCount     int        `json:"attemptCount"     orm:"attempt_count"     description:"本业务操作尝试次数；通用执行记录由宿主任务日志负责"`
	LastAttemptAt    *time.Time `json:"lastAttemptAt"    orm:"last_attempt_at"   description:"最近一次对第三方发起操作时刻"`
	Version          int        `json:"version"          orm:"version"           description:"寄件并发版本"`
	CreatedAt        *time.Time `json:"createdAt"        orm:"created_at"        description:"创建时间，由GoFrame维护"`
	UpdatedAt        *time.Time `json:"updatedAt"        orm:"updated_at"        description:"更新时间，由GoFrame维护"`
	TicketId         int64      `json:"ticketId"         orm:"ticket_id"         description:"补印工单，原始发货为空"`
}
