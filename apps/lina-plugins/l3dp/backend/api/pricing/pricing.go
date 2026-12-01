// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package pricing

import (
	"context"

	"lina-plugin-l3dp/backend/api/pricing/v1"
)

type IPricingV1 interface {
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	Public(ctx context.Context, req *v1.PublicReq) (res *v1.PublicRes, err error)
}
