// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Shop is the golang structure of table plugin_l3dp_shop for DAO operations like Where/Data.
type Shop struct {
	g.Meta            `orm:"table:plugin_l3dp_shop, do:true"`
	Id                any        // 业务主键，自增；插入时不指定
	Code              any        // 永久商户业务编码；软删除后也不复用
	Name              any        // 商户名称
	ContactName       any        // 联系人
	ContactPhone      any        // 联系电话
	Address           any        // 门店地址
	QrcodeFileId      any        // 官方filecap.FileID；二维码生成内容属于本业务，上传和存储复用文件中心
	CommissionRateBps any        // 分佣万分比，1000等于10%；仅影响后续订单
	PayeeSnapshot     any        // 商户结算收款信息，敏感信息应加密或掩码
	Status            any        // active、disabled；停用不解除客户永久绑定
	Version           any        // 资料与分佣配置乐观锁版本
	CreatedBy         any        // 宿主用户域标识；通过usercap解析，不关联宿主内部表
	UpdatedBy         any        // 最后操作的宿主用户域标识
	CreatedAt         *time.Time // 创建时间，由GoFrame维护
	UpdatedAt         *time.Time // 更新时间，由GoFrame维护
	DeletedAt         *time.Time // 资料软删除时间；不清除历史引用或释放永久绑定
}
