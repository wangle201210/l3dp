// This file declares side-effect-free immediate quotations using bounded parallel query arrays.
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/modeling"
)

// QuoteReq accepts matching modelIds[], materialIds[] and quantities[] query arrays, never client amounts.
type QuoteReq struct {
	ShippingProduct  domain.ShippingProduct `json:"shippingProduct,omitempty" v:"in:1,2" dc:"顺丰产品，2标快、1特快，省略默认标快" eg:"2"`
	g.Meta           `path:"/customer/quotation" method:"get" tags:"打印报价" summary:"即时计算打印报价" dc:"批量读取本人模型和有效材料，计算真实体积估重与精确商品金额；不创建报价单。三个数组长度须相同，最大100项，不可重复提交相同模型和材料组合。"`
	ModelIDs         []int64  `json:"modelIds" v:"required" dc:"模型主键数组，1至100项，以modelIds[]=1编码" eg:"[1]"`
	MaterialIDs      []int64  `json:"materialIds" v:"required" dc:"对应材料主键数组，1至100项，以materialIds[]=1编码" eg:"[1]"`
	Quantities       []int    `json:"quantities" v:"required" dc:"对应数量数组，1至100项，以quantities[]=1编码，每项1至10000" eg:"[1]"`
	PostProcessCodes []string `json:"postProcessCodes" dc:"应用于本次各行的启用后处理编码，GET使用postProcessCodes[]=polish，最多50项；省略为空" eg:"[\"polish\"]"`
	Expedited        bool     `json:"expedited" dc:"是否选择本单加急，省略为false，服务端重算费用" eg:"false"`
}

// QuoteRes returns exact integer fen and snapshots for customer confirmation, without trusting them at checkout.
type QuoteRes struct{ modeling.Quotation }
