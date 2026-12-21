// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// WechatBinding is the golang structure of table plugin_l3dp_wechat_binding for DAO operations like Where/Data.
type WechatBinding struct {
	g.Meta       `orm:"table:plugin_l3dp_wechat_binding, do:true"`
	IdentityHash any        // 公众号与已核验微信身份的摘要，不保存明文标识
	Generation   any        // 当前绑定代次，初始无记录为零，只递增
	UpdatedAt    *time.Time // 最近一次推进代次的时间
}
