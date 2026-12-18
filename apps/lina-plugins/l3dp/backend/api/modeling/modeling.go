// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package modeling

import (
	"context"

	"lina-plugin-l3dp/backend/api/modeling/v1"
)

type IModelingV1 interface {
	Register(ctx context.Context, req *v1.RegisterReq) (res *v1.RegisterRes, err error)
	List(ctx context.Context, req *v1.ListReq) (res *v1.ListRes, err error)
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	PlatformList(ctx context.Context, req *v1.PlatformListReq) (res *v1.PlatformListRes, err error)
	Reparse(ctx context.Context, req *v1.ReparseReq) (res *v1.ReparseRes, err error)
	Preview(ctx context.Context, req *v1.PreviewReq) (res *v1.PreviewRes, err error)
	PlatformPreview(ctx context.Context, req *v1.PlatformPreviewReq) (res *v1.PlatformPreviewRes, err error)
	Quote(ctx context.Context, req *v1.QuoteReq) (res *v1.QuoteRes, err error)
	Upload(ctx context.Context, req *v1.UploadReq) (res *v1.UploadRes, err error)
}
