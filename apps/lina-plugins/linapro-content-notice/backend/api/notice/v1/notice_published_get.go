// This file declares an authenticated published-notice read that conceals drafts and other tenants.

package v1

import "github.com/gogf/gf/v2/frame/g"

// PublishedGetReq identifies content in the current authenticated tenant scope.
type PublishedGetReq struct {
	g.Meta `path:"/published-notices/{id}" method:"get" tags:"Notices" summary:"Get a published notice" dc:"Read published notice content by ID in the signed-in user's current tenant; drafts, deleted content and other tenants return the same not-found result."`
	Id     int64 `json:"id" in:"path" v:"required|min:1" dc:"Published notice ID" eg:"1"`
}

// PublishedGetRes never embeds management or persistence models.
type PublishedGetRes struct{ PublishedNoticeItem }
