// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Shop is the golang structure for table shop.
type Shop struct {
	Id                int64      `json:"id"                orm:"id"                  description:"业务主键，自增；插入时不指定"`
	Code              string     `json:"code"              orm:"code"                description:"永久商户业务编码；软删除后也不复用"`
	Name              string     `json:"name"              orm:"name"                description:"商户名称"`
	ContactName       string     `json:"contactName"       orm:"contact_name"        description:"联系人"`
	ContactPhone      string     `json:"contactPhone"      orm:"contact_phone"       description:"联系电话"`
	Address           string     `json:"address"           orm:"address"             description:"门店地址"`
	QrcodeFileId      string     `json:"qrcodeFileId"      orm:"qrcode_file_id"      description:"官方filecap.FileID；二维码生成内容属于本业务，上传和存储复用文件中心"`
	CommissionRateBps int        `json:"commissionRateBps" orm:"commission_rate_bps" description:"分佣万分比，1000等于10%；仅影响后续订单"`
	PayeeSnapshot     string     `json:"payeeSnapshot"     orm:"payee_snapshot"      description:"商户结算收款信息，敏感信息应加密或掩码"`
	Status            string     `json:"status"            orm:"status"              description:"active、disabled；停用不解除客户永久绑定"`
	Version           int        `json:"version"           orm:"version"             description:"资料与分佣配置乐观锁版本"`
	CreatedBy         string     `json:"createdBy"         orm:"created_by"          description:"宿主用户域标识；通过usercap解析，不关联宿主内部表"`
	UpdatedBy         string     `json:"updatedBy"         orm:"updated_by"          description:"最后操作的宿主用户域标识"`
	CreatedAt         *time.Time `json:"createdAt"         orm:"created_at"          description:"创建时间，由GoFrame维护"`
	UpdatedAt         *time.Time `json:"updatedAt"         orm:"updated_at"          description:"更新时间，由GoFrame维护"`
	DeletedAt         *time.Time `json:"deletedAt"         orm:"deleted_at"          description:"资料软删除时间；不清除历史引用或释放永久绑定"`
}
