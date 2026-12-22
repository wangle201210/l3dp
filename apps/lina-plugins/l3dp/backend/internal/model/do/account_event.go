// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// AccountEvent is the golang structure of table plugin_l3dp_account_event for DAO operations like Where/Data.
type AccountEvent struct {
	g.Meta      `orm:"table:plugin_l3dp_account_event, do:true"`
	Id          any        // 事件自增主键，最新事件编号作为客户账号变更版本
	CustomerId  any        // 客户业务档案主键
	ActorId     any        // 实际操作人的宿主账号标识
	Action      any        // 绑定微信 bind、解绑微信 unbind、释放手机号 release
	SubjectHash any        // 完整微信身份（含代次）的 SHA-256 摘要，未绑定微信时释放手机号为空串
	CreatedAt   *time.Time // 事件发生时间，绑定事件记录实际绑定时间
}
