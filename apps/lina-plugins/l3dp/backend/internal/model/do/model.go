// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

// Model is the golang structure of table plugin_l3dp_model for DAO operations like Where/Data.
type Model struct {
	g.Meta             `orm:"table:plugin_l3dp_model, do:true"`
	Id                 any        // 业务主键，自增；插入时不指定
	CustomerId         any        // 模型所有者
	SourceFileId       any        // 官方filecap.FileID；原始模型由文件中心管理
	Sha256             any        // 服务端确认的模型内容摘要
	Extension          any        // 只允许stl、stp、step、obj、3mf
	ArchiveStoragePath any        // 模型首次进入交易时通过官方Storage保留的原件路径；同模型多订单复用
	ArchivedAt         *time.Time // 原件归档完成时间；付款前确认归档可用
	ParseStatus        any        // pending、processing、ready、failed
	ParseVersion       any        // 解析器版本；重解析不改变已下单规格快照
	BaseMetrics        any        // 基础几何指标，统一毫米；保留是否假定单位的标记
	PreviewFileId      any        // 官方filecap.FileID；仅保存解析生成物的引用
	ParseError         any        // 解析失败原因
	ParsedAt           *time.Time // 解析完成时间
	NextActionAt       *time.Time // 宿主调度器下次允许处理本模型的时刻
	AttemptCount       any        // 本模型解析尝试次数，不承担通用任务日志
	LastAttemptAt      *time.Time // 最近一次解析开始时刻
	Version            any        // 解析结果条件提交版本，防止过期处理者覆盖新结果
	CreatedAt          *time.Time // 创建时间，由GoFrame维护
	UpdatedAt          *time.Time // 更新时间，由GoFrame维护
	SizeBytes          any        // 服务端读取原件时确认的字节数快照；新上传单文件不超过100MiB，每单不同原件合计不超过500MiB
	SourceFailureCount any        // 文件执行失败次数；解析自身超时、进程信号终止或非法输出计数，平台故障不计
	SourceFilename     any        // 官方文件中心原始文件名的basename快照；旧记录可为空，展示回退模型编号
}
