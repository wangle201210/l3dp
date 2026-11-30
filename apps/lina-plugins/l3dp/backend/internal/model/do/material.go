// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Material is the golang structure of table plugin_l3dp_material for DAO operations like Where/Data.
type Material struct {
	g.Meta          `orm:"table:plugin_l3dp_material, do:true"`
	Id              any        // 业务主键，自增；插入时不指定
	Code            any        // 材料业务编码，不复用
	Name            any        // 材料名称
	ProcessCode     any        // 打印工艺字典值，开通哪些工艺由业务配置
	Color           any        // 材料颜色
	ImageFileId     any        // 官方filecap.FileID；不复制图片元数据或对象存储位置
	Description     any        // 材料说明
	DensityGCm3     any        // 密度，克每立方厘米，按材料填写
	PricePerGramFen any        // 每克价格，单位分；允许小数分
	PricingParams   any        // 估重策略及参数；最终有效参数需写入报价快照
	Sort            any        // 排序
	Status          any        // active、disabled
	Version         any        // 报价配置版本
	CreatedBy       any        // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy       any        // 最后操作的宿主用户域标识
	CreatedAt       *time.Time // 创建时间，由GoFrame维护
	UpdatedAt       *time.Time // 更新时间，由GoFrame维护
	DeletedAt       *time.Time // 资料软删除时间；不清除历史引用或释放永久绑定
}
