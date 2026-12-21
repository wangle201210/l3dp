// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package accountmanager

import (
	"context"

	"lina-plugin-l3dp/backend/api/accountmanager/v1"
)

type IAccountmanagerV1 interface {
	UploadAvatar(ctx context.Context, req *v1.UploadAvatarReq) (res *v1.UploadAvatarRes, err error)
	PlatformAvatar(ctx context.Context, req *v1.PlatformAvatarReq) (res *v1.PlatformAvatarRes, err error)
	CustomerAvatar(ctx context.Context, req *v1.CustomerAvatarReq) (res *v1.CustomerAvatarRes, err error)
	Get(ctx context.Context, req *v1.GetReq) (res *v1.GetRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	Public(ctx context.Context, req *v1.PublicReq) (res *v1.PublicRes, err error)
	Upload(ctx context.Context, req *v1.UploadReq) (res *v1.UploadRes, err error)
	PlatformQR(ctx context.Context, req *v1.PlatformQRReq) (res *v1.PlatformQRRes, err error)
	CustomerQR(ctx context.Context, req *v1.CustomerQRReq) (res *v1.CustomerQRRes, err error)
}
