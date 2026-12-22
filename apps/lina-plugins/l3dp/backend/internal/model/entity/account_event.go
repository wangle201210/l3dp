// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"time"
)

// AccountEvent is the golang structure for table account_event.
type AccountEvent struct {
	Id          int64      `json:"id"          orm:"id"           description:"事件自增主键，最新事件编号作为客户账号变更版本"`
	CustomerId  int64      `json:"customerId"  orm:"customer_id"  description:"客户业务档案主键"`
	ActorId     string     `json:"actorId"     orm:"actor_id"     description:"实际操作人的宿主账号标识"`
	Action      string     `json:"action"      orm:"action"       description:"绑定微信 bind、解绑微信 unbind、释放手机号 release"`
	SubjectHash string     `json:"subjectHash" orm:"subject_hash" description:"完整微信身份（含代次）的 SHA-256 摘要，未绑定微信时释放手机号为空串"`
	CreatedAt   *time.Time `json:"createdAt"   orm:"created_at"   description:"事件发生时间，绑定事件记录实际绑定时间"`
}
