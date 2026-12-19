// This file declares the platform-only staff routing editor and the read-only template catalog.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/staffalert"
)

// GetReq returns only settings scoped to this platform's current service account.
type GetReq struct {
	g.Meta `path:"/platform/wechat-alerts" method:"get" tags:"微信提醒" summary:"读取微信提醒配置" dc:"管理人员读取本服务号的员工及四类提醒规则，未配置时全部关闭。" permission:"l3dp:wechat-alerts:manage"`
}

// GetRes contains no application secrets.
type GetRes struct{ staffalert.Config }

// UpdateReq replaces the current version, never sending a message from the HTTP handler.
type UpdateReq struct {
	g.Meta `path:"/platform/wechat-alerts" method:"put" tags:"微信提醒" summary:"保存微信提醒配置" dc:"按版本更新已同意接收的工作人员及分类模板。启用前核对服务号模板和字段，停用不再推送。" permission:"l3dp:wechat-alerts:manage"`
	staffalert.Config
}

// UpdateRes returns the stored revision after validation.
type UpdateRes struct{ staffalert.Config }

// TemplatesReq retrieves the actual catalog without using message-send permissions.
type TemplatesReq struct {
	g.Meta `path:"/platform/wechat-alerts/templates" method:"get" tags:"微信提醒" summary:"读取服务号模板" dc:"获取当前服务号可用于业务提醒的已选模板和字段，不包含一次性订阅模板。" permission:"l3dp:wechat-alerts:manage"`
}

// TemplatesRes exposes the supported field schema without examples or credentials.
type TemplatesRes struct {
	Items []staffalert.Template `json:"items" dc:"当前服务号已选业务模板，空表示尚无适用模板" eg:"[]"`
}
