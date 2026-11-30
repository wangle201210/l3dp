// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Customer is the golang structure for table customer.
type Customer struct {
	Id           int64      `json:"id"           orm:"id"            description:"业务主键，自增；插入时不指定"`
	HostUserId   string     `json:"hostUserId"   orm:"host_user_id"  description:"宿主usercap.UserID；不保存账号密码或另发会话"`
	ShopId       int64      `json:"shopId"       orm:"shop_id"       description:"首次有效扫码商户；只允许从未绑定赋值一次"`
	BoundAt      *time.Time `json:"boundAt"      orm:"bound_at"      description:"首次绑定时间；商户停用和软删除不清空"`
	Remark       string     `json:"remark"       orm:"remark"        description:"平台业务备注，不重复维护昵称、头像、手机号或账号状态"`
	CreatedAt    *time.Time `json:"createdAt"    orm:"created_at"    description:"创建时间，由GoFrame维护"`
	UpdatedAt    *time.Time `json:"updatedAt"    orm:"updated_at"    description:"更新时间，由GoFrame维护"`
	RegisteredAt *time.Time `json:"registeredAt" orm:"registered_at" description:"微信登录后显式确认注册时间；为空时不得上传模型或下单"`
}
