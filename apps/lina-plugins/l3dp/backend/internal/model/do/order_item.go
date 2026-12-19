// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// OrderItem is the golang structure of table plugin_l3dp_order_item for DAO operations like Where/Data.
type OrderItem struct {
	g.Meta            `orm:"table:plugin_l3dp_order_item, do:true"`
	Id                any        // 业务主键，自增；插入时不指定
	OrderId           any        // 订单
	ModelId           any        // 模型
	MaterialId        any        // 材料记录
	MaterialSnapshot  any        // 材料名称、工艺、颜色、图片及参数快照
	Quantity          any        // 成交数量
	PrintSpec         any        // 最终毫米尺寸、体积和原文件单位等成交打印规格；首期不提供缩放编辑
	EstimatedWeightG  any        // 单件估重，克
	UnitAmountFen     any        // 单件商品价，分
	GoodsAmountFen    any        // 该明细商品总价，分
	PricingSnapshot   any        // 成交价格计算快照
	CreatedAt         *time.Time // 创建时间，由GoFrame维护
	ProcessCode       any        // 成交工艺字典值快照，用于工艺筛选与统计，不随材料资料修改
	AfterSaleQuantity any        // 申请中或已获准的受损件数，驳回释放
}
