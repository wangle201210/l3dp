// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Address is the golang structure of table plugin_l3dp_address for DAO operations like Where/Data.
type Address struct {
	g.Meta        `orm:"table:plugin_l3dp_address, do:true"`
	Id            any        // 业务主键，自增；插入时不指定
	CustomerId    any        // 所属客户
	ReceiverName  any        // 收件人
	ReceiverPhone any        // 收件电话
	Province      any        // 省
	City          any        // 市
	District      any        // 区县
	Address       any        // 详细地址
	IsDefault     any        // 是否默认，活动地址最多一个默认项
	CreatedAt     *time.Time // 创建时间，由GoFrame维护
	UpdatedAt     *time.Time // 更新时间，由GoFrame维护
	DeletedAt     *time.Time // 资料软删除时间；不清除历史引用或释放永久绑定
}
