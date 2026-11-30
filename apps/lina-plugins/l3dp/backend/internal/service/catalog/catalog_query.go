// This file implements bounded master-data projections and fixed-cost list assembly.

package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// bounded normalizes pagination and permits only explicit business filters.
func bounded(m *gdb.Model, q Query) *gdb.Model {
	if q.Keyword != "" {
		m = m.WhereLike("name", "%"+strings.TrimSpace(q.Keyword)+"%")
	}
	if q.Status != "" {
		m = m.Where("status", q.Status)
	}
	return m.Page(max(q.Page, 1), min(max(q.PageSize, 1), 100))
}

// Shops uses a count plus one page query, without any row-by-row host calls.
func (s *serviceImpl) Shops(ctx context.Context, q Query) (Page[Shop], error) {
	if _, err := s.access.Operator(ctx, "l3dp:shops:read"); err != nil {
		return Page[Shop]{}, err
	}
	var rows []*entity.Shop
	m := bounded(dao.Shop.Ctx(ctx), q).OrderDesc("id")
	total, err := m.Count()
	if err != nil {
		return Page[Shop]{}, domain.Database(err)
	}
	if err = m.Scan(&rows); err != nil {
		return Page[Shop]{}, domain.Database(err)
	}
	items := make([]Shop, 0, len(rows))
	for _, r := range rows {
		items = append(items, shopProjection(r))
	}
	return Page[Shop]{Items: items, Total: total}, nil
}

// shopProjection converts private persistence fields to the stable catalog response.
func shopProjection(r *entity.Shop) Shop {
	return Shop{ID: r.Id, ShopInput: ShopInput{Code: r.Code, Name: r.Name, ContactName: r.ContactName, ContactPhone: r.ContactPhone, Address: r.Address, QrcodeFileID: r.QrcodeFileId, CommissionRateBps: r.CommissionRateBps, Payee: json.RawMessage(r.PayeeSnapshot), Status: r.Status, Version: r.Version}, CreatedAt: domain.Milli(r.CreatedAt), UpdatedAt: domain.Milli(r.UpdatedAt)}
}

// MyShop resolves by the actor mapping; an exact historical unscoped read preserves stopped-shop visibility.
func (s *serviceImpl) MyShop(ctx context.Context) (Shop, error) {
	id, err := s.access.Shop(ctx)
	if err != nil {
		return Shop{}, err
	}
	var row *entity.Shop
	if err = dao.Shop.Ctx(ctx).Unscoped().Where(do.Shop{Id: id}).Scan(&row); err != nil {
		return Shop{}, domain.Database(err)
	}
	if row == nil {
		return Shop{}, domain.NotFound()
	}
	return shopProjection(row), nil
}

// Factories loads only the requested page after host data-scope validation.
func (s *serviceImpl) Factories(ctx context.Context, q Query) (Page[Factory], error) {
	if _, err := s.access.Operator(ctx, "l3dp:factories:read"); err != nil {
		return Page[Factory]{}, err
	}
	var rows []*entity.Factory
	m := bounded(dao.Factory.Ctx(ctx), q).OrderDesc("id")
	total, err := m.Count()
	if err != nil {
		return Page[Factory]{}, domain.Database(err)
	}
	if err = m.Scan(&rows); err != nil {
		return Page[Factory]{}, domain.Database(err)
	}
	items := make([]Factory, 0, len(rows))
	for _, r := range rows {
		items = append(items, Factory{ID: r.Id, FactoryInput: FactoryInput{Code: r.Code, Name: r.Name, ContactName: r.ContactName, ContactPhone: r.ContactPhone, Province: r.Province, City: r.City, District: r.District, Address: r.Address, Status: r.Status, Remark: r.Remark}, CreatedAt: domain.Milli(r.CreatedAt), UpdatedAt: domain.Milli(r.UpdatedAt)})
	}
	return Page[Factory]{Items: items, Total: total}, nil
}

// Materials hides disabled master data from customers; customer requests cannot request platform mode.
func (s *serviceImpl) Materials(ctx context.Context, q Query, platform bool) (Page[Material], error) {
	if platform {
		if _, err := s.access.Operator(ctx, "l3dp:materials:read"); err != nil {
			return Page[Material]{}, err
		}
	} else {
		if _, err := s.access.User(ctx); err != nil {
			return Page[Material]{}, err
		}
		q.Status = string(domain.Active)
	}
	var rows []*entity.Material
	m := bounded(dao.Material.Ctx(ctx), q).OrderAsc(dao.Material.Columns().Sort).OrderDesc(dao.Material.Columns().Id)
	total, err := m.Count()
	if err != nil {
		return Page[Material]{}, domain.Database(err)
	}
	if err = m.Scan(&rows); err != nil {
		return Page[Material]{}, domain.Database(err)
	}
	items := make([]Material, 0, len(rows))
	for _, r := range rows {
		var params PricingParams
		if err = json.Unmarshal([]byte(r.PricingParams), &params); err != nil {
			return Page[Material]{}, domain.Database(err)
		}
		items = append(items, Material{ID: r.Id, MaterialInput: MaterialInput{Code: r.Code, Name: r.Name, ProcessCode: r.ProcessCode, Color: r.Color, ImageFileID: r.ImageFileId, Description: r.Description, Density: r.DensityGCm3, PricePerGramFen: r.PricePerGramFen, PricingParams: params, Sort: r.Sort, Status: r.Status, Version: r.Version}, CreatedAt: domain.Milli(r.CreatedAt), UpdatedAt: domain.Milli(r.UpdatedAt)})
	}
	return Page[Material]{Items: items, Total: total}, nil
}
