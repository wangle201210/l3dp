// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// OrderItem is the golang structure for table order_item.
type OrderItem struct {
	Id                int64      `json:"id"                orm:"id"                  description:"业务主键，自增；插入时不指定"`
	OrderId           int64      `json:"orderId"           orm:"order_id"            description:"订单"`
	ModelId           int64      `json:"modelId"           orm:"model_id"            description:"模型"`
	MaterialId        int64      `json:"materialId"        orm:"material_id"         description:"材料记录"`
	MaterialSnapshot  string     `json:"materialSnapshot"  orm:"material_snapshot"   description:"材料名称、工艺、颜色、图片及参数快照"`
	Quantity          int        `json:"quantity"          orm:"quantity"            description:"成交数量"`
	PrintSpec         string     `json:"printSpec"         orm:"print_spec"          description:"最终毫米尺寸、体积和原文件单位等成交打印规格；首期不提供缩放编辑"`
	EstimatedWeightG  string     `json:"estimatedWeightG"  orm:"estimated_weight_g"  description:"单件估重，克"`
	UnitAmountFen     int64      `json:"unitAmountFen"     orm:"unit_amount_fen"     description:"单件商品价，分"`
	GoodsAmountFen    int64      `json:"goodsAmountFen"    orm:"goods_amount_fen"    description:"该明细商品总价，分"`
	PricingSnapshot   string     `json:"pricingSnapshot"   orm:"pricing_snapshot"    description:"成交价格计算快照"`
	CreatedAt         *time.Time `json:"createdAt"         orm:"created_at"          description:"创建时间，由GoFrame维护"`
	ProcessCode       string     `json:"processCode"       orm:"process_code"        description:"成交工艺字典值快照，用于工艺筛选与统计，不随材料资料修改"`
	AfterSaleQuantity int        `json:"afterSaleQuantity" orm:"after_sale_quantity" description:"申请中或已获准的受损件数，驳回释放"`
}
