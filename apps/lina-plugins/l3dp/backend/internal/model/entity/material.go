// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Material is the golang structure for table material.
type Material struct {
	Id              int64      `json:"id"              orm:"id"                 description:"业务主键，自增；插入时不指定"`
	Code            string     `json:"code"            orm:"code"               description:"材料业务编码，不复用"`
	Name            string     `json:"name"            orm:"name"               description:"材料名称"`
	ProcessCode     string     `json:"processCode"     orm:"process_code"       description:"打印工艺字典值，开通哪些工艺由业务配置"`
	Color           string     `json:"color"           orm:"color"              description:"材料颜色"`
	ImageFileId     string     `json:"imageFileId"     orm:"image_file_id"      description:"官方filecap.FileID；不复制图片元数据或对象存储位置"`
	Description     string     `json:"description"     orm:"description"        description:"材料说明"`
	DensityGCm3     string     `json:"densityGCm3"     orm:"density_g_cm3"      description:"密度，克每立方厘米，按材料填写"`
	PricePerGramFen string     `json:"pricePerGramFen" orm:"price_per_gram_fen" description:"每克价格，单位分；允许小数分"`
	PricingParams   string     `json:"pricingParams"   orm:"pricing_params"     description:"估重策略及参数；最终有效参数需写入报价快照"`
	Sort            int        `json:"sort"            orm:"sort"               description:"排序"`
	Status          string     `json:"status"          orm:"status"             description:"active、disabled"`
	Version         int        `json:"version"         orm:"version"            description:"报价配置版本"`
	CreatedBy       string     `json:"createdBy"       orm:"created_by"         description:"宿主用户域标识；通过usercap解析，不关联宿主内部表"`
	UpdatedBy       string     `json:"updatedBy"       orm:"updated_by"         description:"最后操作的宿主用户域标识"`
	CreatedAt       *time.Time `json:"createdAt"       orm:"created_at"         description:"创建时间，由GoFrame维护"`
	UpdatedAt       *time.Time `json:"updatedAt"       orm:"updated_at"         description:"更新时间，由GoFrame维护"`
	DeletedAt       *time.Time `json:"deletedAt"       orm:"deleted_at"         description:"资料软删除时间；不清除历史引用或释放永久绑定"`
}
