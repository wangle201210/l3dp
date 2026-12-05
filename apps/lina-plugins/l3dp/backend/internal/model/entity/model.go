// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// Model is the golang structure for table model.
type Model struct {
	Id                 int64      `json:"id"                 orm:"id"                   description:"业务主键，自增；插入时不指定"`
	CustomerId         int64      `json:"customerId"         orm:"customer_id"          description:"模型所有者"`
	SourceFileId       string     `json:"sourceFileId"       orm:"source_file_id"       description:"官方filecap.FileID；原始模型由文件中心管理"`
	Sha256             string     `json:"sha256"             orm:"sha256"               description:"服务端确认的模型内容摘要"`
	Extension          string     `json:"extension"          orm:"extension"            description:"只允许stl、stp、step、obj、3mf"`
	ArchiveStoragePath string     `json:"archiveStoragePath" orm:"archive_storage_path" description:"模型首次进入交易时通过官方Storage保留的原件路径；同模型多订单复用"`
	ArchivedAt         *time.Time `json:"archivedAt"         orm:"archived_at"          description:"原件归档完成时间；付款前确认归档可用"`
	ParseStatus        string     `json:"parseStatus"        orm:"parse_status"         description:"pending、processing、ready、failed"`
	ParseVersion       string     `json:"parseVersion"       orm:"parse_version"        description:"解析器版本；重解析不改变已下单规格快照"`
	BaseMetrics        string     `json:"baseMetrics"        orm:"base_metrics"         description:"基础几何指标，统一毫米；保留是否假定单位的标记"`
	PreviewFileId      string     `json:"previewFileId"      orm:"preview_file_id"      description:"官方filecap.FileID；仅保存解析生成物的引用"`
	ParseError         string     `json:"parseError"         orm:"parse_error"          description:"解析失败原因"`
	ParsedAt           *time.Time `json:"parsedAt"           orm:"parsed_at"            description:"解析完成时间"`
	NextActionAt       *time.Time `json:"nextActionAt"       orm:"next_action_at"       description:"宿主调度器下次允许处理本模型的时刻"`
	AttemptCount       int        `json:"attemptCount"       orm:"attempt_count"        description:"本模型解析尝试次数，不承担通用任务日志"`
	LastAttemptAt      *time.Time `json:"lastAttemptAt"      orm:"last_attempt_at"      description:"最近一次解析开始时刻"`
	Version            int        `json:"version"            orm:"version"              description:"解析结果条件提交版本，防止过期处理者覆盖新结果"`
	CreatedAt          *time.Time `json:"createdAt"          orm:"created_at"           description:"创建时间，由GoFrame维护"`
	UpdatedAt          *time.Time `json:"updatedAt"          orm:"updated_at"           description:"更新时间，由GoFrame维护"`
	SizeBytes          int64      `json:"sizeBytes"          orm:"size_bytes"           description:"服务端读取原件时确认的字节数快照；新上传单文件不超过100MiB，每单不同原件合计不超过500MiB"`
	SourceFailureCount int        `json:"sourceFailureCount" orm:"source_failure_count" description:"文件执行失败次数；解析自身超时、进程信号终止或非法输出计数，平台故障不计"`
	SourceFilename     string     `json:"sourceFilename"     orm:"source_filename"      description:"官方文件中心原始文件名的basename快照；旧记录可为空，展示回退模型编号"`
}
