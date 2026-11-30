// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// ShopUser is the golang structure for table shop_user.
type ShopUser struct {
	Id         int64      `json:"id"         orm:"id"           description:"业务主键，自增；插入时不指定"`
	ShopId     int64      `json:"shopId"     orm:"shop_id"      description:"所属商户"`
	HostUserId string     `json:"hostUserId" orm:"host_user_id" description:"usercap.UserID原值，不保存密码或复制sys_user"`
	Status     string     `json:"status"     orm:"status"       description:"active、disabled；撤销映射用停用"`
	CreatedBy  string     `json:"createdBy"  orm:"created_by"   description:"宿主用户域标识；通过usercap解析，不关联宿主内部表"`
	UpdatedBy  string     `json:"updatedBy"  orm:"updated_by"   description:"最后操作的宿主用户域标识"`
	CreatedAt  *time.Time `json:"createdAt"  orm:"created_at"   description:"创建时间，由GoFrame维护"`
	UpdatedAt  *time.Time `json:"updatedAt"  orm:"updated_at"   description:"更新时间，由GoFrame维护"`
}
