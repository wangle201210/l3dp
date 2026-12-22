// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package catalog

import (
	"context"

	"lina-plugin-l3dp/backend/api/catalog/v1"
)

type ICatalogV1 interface {
	Addresses(ctx context.Context, req *v1.AddressesReq) (res *v1.AddressesRes, err error)
	AddressCreate(ctx context.Context, req *v1.AddressCreateReq) (res *v1.AddressCreateRes, err error)
	AddressUpdate(ctx context.Context, req *v1.AddressUpdateReq) (res *v1.AddressUpdateRes, err error)
	AddressDelete(ctx context.Context, req *v1.AddressDeleteReq) (res *v1.AddressDeleteRes, err error)
	CustomerAccount(ctx context.Context, req *v1.CustomerAccountReq) (res *v1.CustomerAccountRes, err error)
	CustomerOpenID(ctx context.Context, req *v1.CustomerOpenIDReq) (res *v1.CustomerOpenIDRes, err error)
	CustomerRelease(ctx context.Context, req *v1.CustomerReleaseReq) (res *v1.CustomerReleaseRes, err error)
	FactoryList(ctx context.Context, req *v1.FactoryListReq) (res *v1.FactoryListRes, err error)
	FactoryCreate(ctx context.Context, req *v1.FactoryCreateReq) (res *v1.FactoryCreateRes, err error)
	FactoryUpdate(ctx context.Context, req *v1.FactoryUpdateReq) (res *v1.FactoryUpdateRes, err error)
	FactoryDelete(ctx context.Context, req *v1.FactoryDeleteReq) (res *v1.FactoryDeleteRes, err error)
	FactorySuggestions(ctx context.Context, req *v1.FactorySuggestionsReq) (res *v1.FactorySuggestionsRes, err error)
	MaterialList(ctx context.Context, req *v1.MaterialListReq) (res *v1.MaterialListRes, err error)
	MaterialCreate(ctx context.Context, req *v1.MaterialCreateReq) (res *v1.MaterialCreateRes, err error)
	MaterialUpdate(ctx context.Context, req *v1.MaterialUpdateReq) (res *v1.MaterialUpdateRes, err error)
	MaterialDelete(ctx context.Context, req *v1.MaterialDeleteReq) (res *v1.MaterialDeleteRes, err error)
	QRCodeCreate(ctx context.Context, req *v1.QRCodeCreateReq) (res *v1.QRCodeCreateRes, err error)
	QRCodeGet(ctx context.Context, req *v1.QRCodeGetReq) (res *v1.QRCodeGetRes, err error)
	RegistrationGet(ctx context.Context, req *v1.RegistrationGetReq) (res *v1.RegistrationGetRes, err error)
	RegistrationCreate(ctx context.Context, req *v1.RegistrationCreateReq) (res *v1.RegistrationCreateRes, err error)
	BindWechat(ctx context.Context, req *v1.BindWechatReq) (res *v1.BindWechatRes, err error)
	WechatProfile(ctx context.Context, req *v1.WechatProfileReq) (res *v1.WechatProfileRes, err error)
	MyShop(ctx context.Context, req *v1.MyShopReq) (res *v1.MyShopRes, err error)
	Members(ctx context.Context, req *v1.MembersReq) (res *v1.MembersRes, err error)
	MemberPut(ctx context.Context, req *v1.MemberPutReq) (res *v1.MemberPutRes, err error)
	Customers(ctx context.Context, req *v1.CustomersReq) (res *v1.CustomersRes, err error)
	Bind(ctx context.Context, req *v1.BindReq) (res *v1.BindRes, err error)
	PublicMaterials(ctx context.Context, req *v1.PublicMaterialsReq) (res *v1.PublicMaterialsRes, err error)
	ShopList(ctx context.Context, req *v1.ShopListReq) (res *v1.ShopListRes, err error)
	ShopCreate(ctx context.Context, req *v1.ShopCreateReq) (res *v1.ShopCreateRes, err error)
	ShopUpdate(ctx context.Context, req *v1.ShopUpdateReq) (res *v1.ShopUpdateRes, err error)
	ShopDelete(ctx context.Context, req *v1.ShopDeleteReq) (res *v1.ShopDeleteRes, err error)
	WechatAddressSignature(ctx context.Context, req *v1.WechatAddressSignatureReq) (res *v1.WechatAddressSignatureRes, err error)
}
