// This file separates global platform contact editing from an ordinary customer's read-only publication.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// GetReq reads the one global editable document.
type GetReq struct {
	g.Meta `path:"/platform/account-manager" method:"get" tags:"客户经理" summary:"客户经理设置" dc:"平台按专用权限读取一份全平台共享联系卡；未配置时返回空字段和版本0。" permission:"l3dp:account-manager:read"`
}

// GetRes exposes only the editable document, never a storage path.
type GetRes struct{ accountmanager.Manager }

// UpdateReq replaces the complete contact card with optimistic version protection.
type UpdateReq struct {
	g.Meta `path:"/platform/account-manager" method:"put" tags:"客户经理" summary:"保存客户经理" dc:"姓名必填，其余字段可空；手机和邮箱可独立隐藏，空图片标识移除对应头像或二维码。版本不符拒绝，保存成功版本加1，不创建客户经理账号或分配关系。" permission:"l3dp:account-manager:write"`
	accountmanager.Manager
}

// UpdateRes returns the newly published authoritative version.
type UpdateRes struct{ accountmanager.Manager }

// PublicReq allows a logged-in ordinary customer before printing registration; administrator and merchant identities remain excluded.
type PublicReq struct {
	g.Meta `path:"/customer/account-manager" method:"get" tags:"客户经理" summary:"专属客户经理" dc:"普通登录客户读取全平台共享姓名、岗位、公开的联系方式及头像、二维码可用标记；无需先确认打印注册，不暴露文件或存储标识。"`
}

// PublicRes contains the read-only contact publication.
type PublicRes struct{ accountmanager.Contact }
