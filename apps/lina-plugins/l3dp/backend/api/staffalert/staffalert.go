// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package staffalert

import (
	"context"

	"lina-plugin-l3dp/backend/api/staffalert/v1"
)

type IStaffalertV1 interface {
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	Templates(ctx context.Context, req *v1.TemplatesReq) (res *v1.TemplatesRes, err error)
}
