// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package insight

import (
	"context"

	"lina-plugin-l3dp/backend/api/insight/v1"
)

type IInsightV1 interface {
	Platform(ctx context.Context, req *v1.PlatformReq) (res *v1.PlatformRes, err error)
	Shop(ctx context.Context, req *v1.ShopReq) (res *v1.ShopRes, err error)
}
