// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Factory is the golang structure of table plugin_l3dp_factory for DAO operations like Where/Data.
type Factory struct {
	g.Meta                `orm:"table:plugin_l3dp_factory, do:true"`
	Id                    any        // 业务主键，自增；插入时不指定
	Code                  any        // 工厂业务编码，不复用
	Name                  any        // 工厂名称
	ContactName           any        // 取件联系人
	ContactPhone          any        // 取件联系电话
	Province              any        // 寄件省
	City                  any        // 寄件市
	District              any        // 寄件区县
	Address               any        // 寄件详细地址
	Status                any        // active、disabled
	Remark                any        // 内部生产协调说明
	CreatedBy             any        // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy             any        // 最后操作的宿主用户域标识
	CreatedAt             *time.Time // 创建时间，由GoFrame维护
	UpdatedAt             *time.Time // 更新时间，由GoFrame维护
	DeletedAt             *time.Time // 资料软删除时间；不清除历史引用或释放永久绑定
	SupportedProcessCodes any        // 工厂明确支持的工艺字典值；空数组不参与智能推荐
	MaxConcurrentOrders   any        // 待生产与生产中订单合计上限，0表示未设置，不冒充设备产能
	Version               any        // 乐观锁版本，更新时必须匹配读取版本
}
