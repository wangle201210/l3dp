// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package h5

import (
	"context"

	"lina-plugin-l3dp/backend/api/h5/v1"
)

type IH5V1 interface {
	Landing(ctx context.Context, req *v1.LandingReq) (res *v1.LandingRes, err error)
	ShareLogo(ctx context.Context, req *v1.ShareLogoReq) (res *v1.ShareLogoRes, err error)
}
