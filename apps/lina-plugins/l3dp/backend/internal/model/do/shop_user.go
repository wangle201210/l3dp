// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// ShopUser is the golang structure of table plugin_l3dp_shop_user for DAO operations like Where/Data.
type ShopUser struct {
	g.Meta     `orm:"table:plugin_l3dp_shop_user, do:true"`
	Id         any        // 业务主键，自增；插入时不指定
	ShopId     any        // 所属商户
	HostUserId any        // usercap.UserID原值，不保存密码或复制sys_user
	Status     any        // active、disabled；撤销映射用停用
	CreatedBy  any        // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy  any        // 最后操作的宿主用户域标识
	CreatedAt  *time.Time // 创建时间，由GoFrame维护
	UpdatedAt  *time.Time // 更新时间，由GoFrame维护
}
