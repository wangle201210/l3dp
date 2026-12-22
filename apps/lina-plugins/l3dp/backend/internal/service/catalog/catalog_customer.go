// This file implements atomic first-shop attribution and serialized owned address-book changes.

package catalog

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// Customers lists a bounded page and resolves historical shop names in one set query.
func (s *serviceImpl) Customers(ctx context.Context, q Query) (Page[Customer], error) {
	if _, err := s.access.Operator(ctx, "l3dp:customers:read"); err != nil {
		return Page[Customer]{}, err
	}
	var rows []*entity.Customer
	m := dao.Customer.Ctx(ctx)
	if q.Keyword != "" {
		m = m.WhereLike(dao.Customer.Columns().HostUserId, "%"+q.Keyword+"%")
	}
	total, err := m.Count()
	if err != nil {
		return Page[Customer]{}, domain.Database(err)
	}
	if err = m.Page(max(q.Page, 1), min(max(q.PageSize, 1), 100)).OrderDesc("id").Scan(&rows); err != nil {
		return Page[Customer]{}, domain.Database(err)
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ShopId > 0 {
			ids = append(ids, r.ShopId)
		}
	}
	shops := make(map[int64]string)
	if len(ids) > 0 {
		var list []*entity.Shop
		if err = dao.Shop.Ctx(ctx).Unscoped().WhereIn("id", ids).Scan(&list); err != nil {
			return Page[Customer]{}, domain.Database(err)
		}
		for _, r := range list {
			shops[r.Id] = r.Name
		}
	}
	items := make([]Customer, 0, len(rows))
	for _, r := range rows {
		items = append(items, Customer{ID: r.Id, HostUserID: r.HostUserId, ShopID: r.ShopId, ShopName: shops[r.ShopId], BoundAt: domain.Milli(r.BoundAt), Remark: r.Remark, RegisteredAt: domain.Milli(r.RegisteredAt)})
	}
	if err := s.enrichCustomers(ctx, items); err != nil {
		return Page[Customer]{}, err
	}
	return Page[Customer]{Items: items, Total: total}, nil
}

// BindShop shares the registration row lock. Confirmation freezes both shop and direct attribution.
func (s *serviceImpl) BindShop(ctx context.Context, code string) (PublicCustomer, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return PublicCustomer{}, err
	}
	var out PublicCustomer
	err = dao.Customer.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Customer
		if err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: cid}).LockUpdate().Scan(&row); err != nil {
			return domain.Database(err)
		}
		if row == nil {
			return domain.NotFound()
		}
		if row.ShopId == 0 && row.RegisteredAt != nil {
			// A registered direct customer never resolves the newly scanned shop.
			out = PublicCustomer{ID: row.Id}
			return nil
		}
		if row.ShopId == 0 {
			var shop *entity.Shop
			if err := dao.Shop.Ctx(ctx).Where(do.Shop{Code: strings.TrimSpace(code), Status: domain.Active}).LockUpdate().Scan(&shop); err != nil {
				return domain.Database(err)
			}
			if shop == nil {
				return domain.NotFound()
			}
			now := time.Now().UTC()
			r, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: cid}).
				WhereNull("shop_id").WhereNull("registered_at").
				Data(do.Customer{ShopId: shop.Id, BoundAt: &now}).Update()
			if err = changed(r, err); err != nil {
				return err
			}
			row.ShopId = shop.Id
			row.BoundAt = &now
		}
		var shop *entity.Shop
		if err := dao.Shop.Ctx(ctx).Unscoped().Where(do.Shop{Id: row.ShopId}).Scan(&shop); err != nil {
			return domain.Database(err)
		}
		if shop == nil {
			return domain.NotFound()
		}
		out = PublicCustomer{ID: row.Id, ShopID: row.ShopId, ShopName: shop.Name, BoundAt: domain.Milli(row.BoundAt)}
		return nil
	})
	return out, err
}

// Addresses reads only the authenticated business customer's undeleted entries.
func (s *serviceImpl) Addresses(ctx context.Context) ([]Address, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return nil, err
	}
	var rows []*entity.Address
	if err = dao.Address.Ctx(ctx).Where(do.Address{CustomerId: cid}).OrderDesc("is_default").OrderDesc("id").Limit(100).Scan(&rows); err != nil {
		return nil, domain.Database(err)
	}
	items := make([]Address, 0, len(rows))
	for _, r := range rows {
		digest := domain.AddressDigest(r.ReceiverName, r.ReceiverPhone, r.Province, r.City, r.District, r.Address)
		items = append(items, Address{ID: r.Id, Digest: digest, AddressInput: AddressInput{ReceiverName: r.ReceiverName, ReceiverPhone: r.ReceiverPhone, Province: r.Province, City: r.City, District: r.District, Address: r.Address, IsDefault: r.IsDefault}})
	}
	return items, nil
}

// SaveAddress locks the customer to make simultaneous default changes deterministic.
func (s *serviceImpl) SaveAddress(ctx context.Context, id int64, in AddressInput) (int64, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return 0, err
	}
	if !domain.ValidSFAddress(in.ReceiverName, in.ReceiverPhone, in.Province, in.City, in.District, in.Address) {
		return 0, domain.Invalid()
	}
	err = dao.Customer.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var customer *entity.Customer
		if err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: cid}).LockUpdate().Scan(&customer); err != nil {
			return domain.Database(err)
		}
		if customer == nil {
			return domain.NotFound()
		}
		if id > 0 {
			n, err := dao.Address.Ctx(ctx).Where(do.Address{Id: id, CustomerId: cid}).Count()
			if err != nil {
				return domain.Database(err)
			}
			if n != 1 {
				return domain.NotFound()
			}
		} else {
			n, err := dao.Address.Ctx(ctx).Where(do.Address{CustomerId: cid}).Count()
			if err != nil {
				return domain.Database(err)
			}
			if n >= 100 {
				return domain.Invalid()
			}
		}
		if in.IsDefault {
			if _, err := dao.Address.Ctx(ctx).Where(do.Address{CustomerId: cid, IsDefault: true}).Data(do.Address{IsDefault: false}).Update(); err != nil {
				return domain.Database(err)
			}
		}
		data := do.Address{CustomerId: cid, ReceiverName: in.ReceiverName, ReceiverPhone: in.ReceiverPhone, Province: in.Province, City: in.City, District: in.District, Address: in.Address, IsDefault: in.IsDefault}
		if id == 0 {
			var err error
			id, err = dao.Address.Ctx(ctx).Data(data).InsertAndGetId()
			if err != nil {
				return domain.Database(err)
			}
			return nil
		}
		r, err := dao.Address.Ctx(ctx).Where(do.Address{Id: id, CustomerId: cid}).Data(data).Update()
		return changed(r, err)
	})
	return id, err
}

// DeleteAddress protects ownership and lets GoFrame perform soft deletion.
func (s *serviceImpl) DeleteAddress(ctx context.Context, id int64) error {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return err
	}
	r, err := dao.Address.Ctx(ctx).Where(do.Address{Id: id, CustomerId: cid}).Delete()
	return changed(r, err)
}
