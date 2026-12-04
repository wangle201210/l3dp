// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Factory is the golang structure for table factory.
type Factory struct {
	Id                    int64      `json:"id"                    orm:"id"                      description:"业务主键，自增；插入时不指定"`
	Code                  string     `json:"code"                  orm:"code"                    description:"工厂业务编码，不复用"`
	Name                  string     `json:"name"                  orm:"name"                    description:"工厂名称"`
	ContactName           string     `json:"contactName"           orm:"contact_name"            description:"取件联系人"`
	ContactPhone          string     `json:"contactPhone"          orm:"contact_phone"           description:"取件联系电话"`
	Province              string     `json:"province"              orm:"province"                description:"寄件省"`
	City                  string     `json:"city"                  orm:"city"                    description:"寄件市"`
	District              string     `json:"district"              orm:"district"                description:"寄件区县"`
	Address               string     `json:"address"               orm:"address"                 description:"寄件详细地址"`
	Status                string     `json:"status"                orm:"status"                  description:"active、disabled"`
	Remark                string     `json:"remark"                orm:"remark"                  description:"内部生产协调说明"`
	CreatedBy             string     `json:"createdBy"             orm:"created_by"              description:"宿主用户域标识；通过usercap解析，不关联宿主内部表"`
	UpdatedBy             string     `json:"updatedBy"             orm:"updated_by"              description:"最后操作的宿主用户域标识"`
	CreatedAt             *time.Time `json:"createdAt"             orm:"created_at"              description:"创建时间，由GoFrame维护"`
	UpdatedAt             *time.Time `json:"updatedAt"             orm:"updated_at"              description:"更新时间，由GoFrame维护"`
	DeletedAt             *time.Time `json:"deletedAt"             orm:"deleted_at"              description:"资料软删除时间；不清除历史引用或释放永久绑定"`
	SupportedProcessCodes string     `json:"supportedProcessCodes" orm:"supported_process_codes" description:"工厂明确支持的工艺字典值；空数组不参与智能推荐"`
	MaxConcurrentOrders   int        `json:"maxConcurrentOrders"   orm:"max_concurrent_orders"   description:"待生产与生产中订单合计上限，0表示未设置，不冒充设备产能"`
	Version               int        `json:"version"               orm:"version"                 description:"乐观锁版本，更新时必须匹配读取版本"`
}
