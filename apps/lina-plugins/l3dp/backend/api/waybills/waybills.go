// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package waybills

import (
	"context"

	"lina-plugin-l3dp/backend/api/waybills/v1"
)

type IWaybillsV1 interface {
	Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error)
	List(ctx context.Context, req *v1.ListReq) (res *v1.ListRes, err error)
}
