// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Address is the golang structure for table address.
type Address struct {
	Id            int64      `json:"id"            orm:"id"             description:"业务主键，自增；插入时不指定"`
	CustomerId    int64      `json:"customerId"    orm:"customer_id"    description:"所属客户"`
	ReceiverName  string     `json:"receiverName"  orm:"receiver_name"  description:"收件人"`
	ReceiverPhone string     `json:"receiverPhone" orm:"receiver_phone" description:"收件电话"`
	Province      string     `json:"province"      orm:"province"       description:"省"`
	City          string     `json:"city"          orm:"city"           description:"市"`
	District      string     `json:"district"      orm:"district"       description:"区县"`
	Address       string     `json:"address"       orm:"address"        description:"详细地址"`
	IsDefault     bool       `json:"isDefault"     orm:"is_default"     description:"是否默认，活动地址最多一个默认项"`
	CreatedAt     *time.Time `json:"createdAt"     orm:"created_at"     description:"创建时间，由GoFrame维护"`
	UpdatedAt     *time.Time `json:"updatedAt"     orm:"updated_at"     description:"更新时间，由GoFrame维护"`
	DeletedAt     *time.Time `json:"deletedAt"     orm:"deleted_at"     description:"资料软删除时间；不清除历史引用或释放永久绑定"`
}
