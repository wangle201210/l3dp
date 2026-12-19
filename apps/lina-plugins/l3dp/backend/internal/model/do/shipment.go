// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Shipment is the golang structure of table plugin_l3dp_shipment for DAO operations like Where/Data.
type Shipment struct {
	g.Meta           `orm:"table:plugin_l3dp_shipment, do:true"`
	Id               any        // 业务主键，自增；插入时不指定
	OrderId          any        // 商业订单
	FactoryId        any        // 本次寄件取件工厂；创建时从订单读取并保存
	RequestNo        any        // 平台顺丰请求幂等号
	AttemptNo        any        // 原运单明确取消后的合法重新叫件序号
	CarrierProduct   any        // 实际接入的顺丰产品
	CarrierOrderNo   any        // 顺丰受理订单号
	TrackingNo       any        // 顺丰运单号，由系统获取
	SenderSnapshot   any        // 工厂寄件联系人、电话、地址快照
	ReceiverSnapshot any        // 客户收件地址快照
	PackageSnapshot  any        // 件数、包裹参数等请求快照
	PickupStartAt    *time.Time // 预约取件开始时间
	PickupEndAt      *time.Time // 预约取件结束时间
	Status           any        // created、unknown、ordered、picked_up、delivered、cancelled、failed
	HandedOverAt     *time.Time // 平台记录的工厂交件时刻
	PickedUpAt       *time.Time // 顺丰确认实际揽收时刻
	DeliveredAt      *time.Time // 顺丰确认签收时刻
	LastError        any        // 叫件或轨迹异常说明
	NextActionAt     *time.Time // 宿主调度器下次查询或重试的时刻
	AttemptCount     any        // 本业务操作尝试次数；通用执行记录由宿主任务日志负责
	LastAttemptAt    *time.Time // 最近一次对第三方发起操作时刻
	Version          any        // 寄件并发版本
	CreatedAt        *time.Time // 创建时间，由GoFrame维护
	UpdatedAt        *time.Time // 更新时间，由GoFrame维护
	TicketId         any        // 补印工单，原始发货为空
}
