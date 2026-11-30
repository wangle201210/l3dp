// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// ServiceMessage is the golang structure of table plugin_l3dp_service_message for DAO operations like Where/Data.
type ServiceMessage struct {
	g.Meta           `orm:"table:plugin_l3dp_service_message, do:true"`
	Id               any        // 业务主键，自增；插入时不指定
	TicketId         any        // 工单
	SenderType       any        // customer、operator、system
	CustomerId       any        // 客户发送者
	OperatorId       any        // 客服发送者宿主用户域标识
	Content          any        // 消息正文
	AttachmentFileId any        // 官方filecap.FileID；附件上传下载复用文件中心，另校验工单可见性
	ClientMessageKey any        // 发送方稳定消息幂等键
	CreatedAt        *time.Time // 创建时间，由GoFrame维护
}
