// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package wxauth

import (
	"context"

	"lina-plugin-l3dp/backend/api/wxauth/v1"
)

type IWxauthV1 interface {
	Authorize(ctx context.Context, req *v1.AuthorizeReq) (res *v1.AuthorizeRes, err error)
	Callback(ctx context.Context, req *v1.CallbackReq) (res *v1.CallbackRes, err error)
	ShareSignature(ctx context.Context, req *v1.ShareSignatureReq) (res *v1.ShareSignatureRes, err error)
}
