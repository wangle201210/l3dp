// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// WechatBinding is the golang structure for table wechat_binding.
type WechatBinding struct {
	IdentityHash string     `json:"identityHash" orm:"identity_hash" description:"公众号与已核验微信身份的摘要，不保存明文标识"`
	Generation   int64      `json:"generation"   orm:"generation"    description:"当前绑定代次，初始无记录为零，只递增"`
	UpdatedAt    *time.Time `json:"updatedAt"    orm:"updated_at"    description:"最近一次推进代次的时间"`
}
