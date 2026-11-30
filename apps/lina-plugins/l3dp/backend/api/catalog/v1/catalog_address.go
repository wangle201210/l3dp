// This file declares typed catalog routes; authorization is enforced by host middleware and business scope.

package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"lina-plugin-l3dp/backend/internal/service/catalog"
)

// AddressesReq lists only owned customer addresses.
type AddressesReq struct {
	g.Meta `path:"/customer/addresses" method:"get" tags:"地址" summary:"收货地址簿" dc:"查询本人未删除的收货地址，最多100条。"`
}

// AddressesRes projects the customer's address book.
type AddressesRes struct {
	Items []catalog.Address `json:"items" dc:"地址列表" eg:"[]"`
}

// AddressCreateReq creates an owned address.
type AddressCreateReq struct {
	g.Meta `path:"/customer/addresses" method:"post" tags:"地址" summary:"新增地址" dc:"新增本人收货地址，默认地址切换与其他写入串行化。"`
	catalog.AddressInput
}

// AddressCreateRes identifies the created address.
type AddressCreateRes struct {
	ID int64 `json:"id" dc:"地址主键" eg:"1"`
}

// AddressUpdateReq edits only an owned address.
type AddressUpdateReq struct {
	g.Meta `path:"/customer/addresses/{id}" method:"put" tags:"地址" summary:"编辑地址" dc:"修改本人地址，已创建订单的收货快照不变。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"地址主键" eg:"1"`
	catalog.AddressInput
}

// AddressUpdateRes acknowledges the edit.
type AddressUpdateRes struct{}

// AddressDeleteReq removes only the caller's address.
type AddressDeleteReq struct {
	g.Meta `path:"/customer/addresses/{id}" method:"delete" tags:"地址" summary:"删除地址" dc:"软删除本人地址，不修改历史订单快照。"`
	ID     int64 `json:"id" in:"path" v:"required|min:1" dc:"地址主键" eg:"1"`
}

// AddressDeleteRes acknowledges soft deletion.
type AddressDeleteRes struct{}
