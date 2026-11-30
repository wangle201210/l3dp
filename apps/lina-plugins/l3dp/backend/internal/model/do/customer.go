// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Customer is the golang structure of table plugin_l3dp_customer for DAO operations like Where/Data.
type Customer struct {
	g.Meta       `orm:"table:plugin_l3dp_customer, do:true"`
	Id           any        // 业务主键，自增；插入时不指定
	HostUserId   any        // 宿主usercap.UserID；不保存账号密码或另发会话
	ShopId       any        // 首次有效扫码商户；只允许从未绑定赋值一次
	BoundAt      *time.Time // 首次绑定时间；商户停用和软删除不清空
	Remark       any        // 平台业务备注，不重复维护昵称、头像、手机号或账号状态
	CreatedAt    *time.Time // 创建时间，由GoFrame维护
	UpdatedAt    *time.Time // 更新时间，由GoFrame维护
	RegisteredAt *time.Time // 微信登录后显式确认注册时间；为空时不得上传模型或下单
}
