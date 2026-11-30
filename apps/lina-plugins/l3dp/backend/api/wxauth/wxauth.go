// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package wxauth

import (
	"context"

	"lina-plugin-l3dp/backend/api/wxauth/v1"
)

type IWxauthV1 interface {
	Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error)
}
