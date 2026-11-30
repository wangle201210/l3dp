// This file declares authenticated published-content listing without notice-management permissions.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PublishedListReq reads only published, undeleted content in the current tenant.
type PublishedListReq struct {
	g.Meta   `path:"/published-notices" method:"get" tags:"Notices" summary:"List published notices" dc:"Read a bounded page of published notices in the signed-in user's current tenant, without granting notice-management access."`
	PageNum  int `json:"pageNum" d:"1" v:"min:1" dc:"Page number, starting from one; defaults to one" eg:"1"`
	PageSize int `json:"pageSize" d:"10" v:"between:1,100" dc:"Number of items per page, from one to one hundred; defaults to ten" eg:"10"`
}

// PublishedListRes excludes drafts, management fields and out-of-scope counts.
type PublishedListRes struct {
	List  []*PublishedNoticeItem `json:"list" dc:"Published notice content in the requested tenant page" eg:"[]"`
	Total int                    `json:"total" dc:"Total published, undeleted notices in the current tenant" eg:"1"`
}
