// This file applies explicit master-data writes through generated DO objects and version guards.

package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// recordStatus accepts only persisted dictionary machine values.
func recordStatus(v string) bool { return v == string(domain.Active) || v == string(domain.Disabled) }

// changed requires a matched row; it never treats a missing/stale write as successful.
func changed(r sql.Result, err error) error {
	if err != nil {
		return domain.Database(err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		return domain.Conflict()
	}
	return nil
}

// ownedFile delegates all host visibility and data-scope checks to the official file capability.
func (s *serviceImpl) ownedFile(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	return s.files.EnsureVisible(ctx, []filecap.FileID{filecap.FileID(id)})
}

// SaveShop keeps the code stable and snapshots future pricing configuration through optimistic locking.
func (s *serviceImpl) SaveShop(ctx context.Context, id int64, in ShopInput) (int64, error) {
	u, err := s.access.Operator(ctx, "l3dp:shops:write")
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(in.Name) == "" || !shopCode(in.Code) || !recordStatus(in.Status) || in.CommissionRateBps < 0 || in.CommissionRateBps > 10000 {
		return 0, domain.Invalid()
	}
	if len(in.Payee) == 0 {
		in.Payee = json.RawMessage(`{}`)
	}
	var payee map[string]json.RawMessage
	if err = json.Unmarshal(in.Payee, &payee); err != nil || payee == nil {
		return 0, domain.Invalid()
	}
	data := do.Shop{Name: strings.TrimSpace(in.Name), ContactName: in.ContactName, ContactPhone: in.ContactPhone, Address: in.Address, CommissionRateBps: in.CommissionRateBps, PayeeSnapshot: string(in.Payee), Status: in.Status, UpdatedBy: u}
	if id == 0 {
		data.Code = in.Code
		data.CreatedBy = u
		newID, err := dao.Shop.Ctx(ctx).Data(data).InsertAndGetId()
		if err != nil {
			return 0, domain.Database(err)
		}
		return newID, nil
	}
	data.Version = gdb.Raw("version + 1")
	r, err := dao.Shop.Ctx(ctx).Where(do.Shop{Id: id, Version: in.Version, Code: in.Code}).Data(data).Update()
	if err = changed(r, err); err != nil {
		return 0, err
	}
	return id, nil
}

// shopCode accepts the stable database code alphabet used by the H5 merchant landing URL.
func shopCode(value string) bool {
	if len(value) < 1 || len(value) > 32 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

// DeleteShop serializes with SetMember before checking that all memberships have been revoked.
func (s *serviceImpl) DeleteShop(ctx context.Context, id int64) error {
	if _, err := s.access.Operator(ctx, "l3dp:shops:write"); err != nil {
		return err
	}
	return dao.Shop.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var shop *entity.Shop
		if err := dao.Shop.Ctx(ctx).Fields(dao.Shop.Columns().Id).Where(do.Shop{Id: id}).LockUpdate().Scan(&shop); err != nil {
			return domain.Database(err)
		}
		if shop == nil {
			return domain.NotFound()
		}
		active, err := dao.ShopUser.Ctx(ctx).Where(do.ShopUser{ShopId: id, Status: domain.Active}).Exist()
		if err != nil {
			return domain.Database(err)
		}
		if active {
			return bizerr.NewCode(codeShopActiveMembers)
		}
		return changed(dao.Shop.Ctx(ctx).Where(do.Shop{Id: id}).Delete())
	})
}

// SetMember checks host visibility for grants. Revocation affects only an exact existing plugin mapping.
func (s *serviceImpl) SetMember(ctx context.Context, id int64, in MemberInput) error {
	u, err := s.access.Operator(ctx, "l3dp:shops:write")
	if err != nil {
		return err
	}
	if in.HostUserID == "" || !recordStatus(in.Status) {
		return domain.Invalid()
	}
	revoke := in.Status == string(domain.Disabled)
	if !revoke {
		// The host accepts padded numeric IDs, but the membership key is its canonical string.
		id, parseErr := strconv.Atoi(strings.TrimSpace(in.HostUserID))
		if parseErr != nil || id <= 0 {
			return domain.Invalid()
		}
		in.HostUserID = strconv.Itoa(id)
		if in.HostUserID == u {
			return bizerr.NewCode(codeShopSelfGrant)
		}
		if err = s.users.EnsureVisible(ctx, []usercap.UserID{usercap.UserID(in.HostUserID)}); err != nil {
			return err
		}
	}
	return dao.Shop.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		var shop *entity.Shop
		target := dao.Shop.Ctx(ctx).Fields(dao.Shop.Columns().Id).Where(do.Shop{Id: id})
		// Historical soft-deleted shops may still have members. Allow only exact revocations.
		if revoke {
			target = target.Unscoped()
		}
		if err := target.LockUpdate().Scan(&shop); err != nil {
			return domain.Database(err)
		}
		if shop == nil {
			return domain.NotFound()
		}
		var member *entity.ShopUser
		scope := do.ShopUser{HostUserId: in.HostUserID}
		if revoke {
			scope.ShopId = id
		}
		if err := dao.ShopUser.Ctx(ctx).Where(scope).Scan(&member); err != nil {
			return domain.Database(err)
		}
		if member == nil {
			if revoke {
				return domain.NotFound()
			}
			_, err := dao.ShopUser.Ctx(ctx).Data(do.ShopUser{ShopId: id, HostUserId: in.HostUserID, Status: in.Status, CreatedBy: u, UpdatedBy: u}).Insert()
			if err != nil {
				return domain.Database(err)
			}
			return nil
		}
		if member.ShopId != id {
			return domain.Conflict()
		}
		r, err := dao.ShopUser.Ctx(ctx).Where(do.ShopUser{Id: member.Id, ShopId: id}).Data(do.ShopUser{Status: in.Status, UpdatedBy: u}).Update()
		return changed(r, err)
	})
}

// Members returns existing mappings in one page without fetching each user's private profile.
func (s *serviceImpl) Members(ctx context.Context, id int64, q Query) (Page[Member], error) {
	if _, err := s.access.Operator(ctx, "l3dp:shops:read"); err != nil {
		return Page[Member]{}, err
	}
	var rows []*entity.ShopUser
	m := dao.ShopUser.Ctx(ctx).Where(do.ShopUser{ShopId: id})
	total, err := m.Count()
	if err != nil {
		return Page[Member]{}, domain.Database(err)
	}
	if err = m.Page(max(q.Page, 1), min(max(q.PageSize, 1), 100)).OrderDesc("id").Scan(&rows); err != nil {
		return Page[Member]{}, domain.Database(err)
	}
	items := make([]Member, 0, len(rows))
	for _, r := range rows {
		items = append(items, Member{ID: r.Id, ShopID: r.ShopId, MemberInput: MemberInput{HostUserID: r.HostUserId, Status: r.Status}})
	}
	return Page[Member]{Items: items, Total: total}, nil
}

// SaveFactory persists a pickup contact/address without adding factory user credentials.
func (s *serviceImpl) SaveFactory(ctx context.Context, id int64, in FactoryInput) (int64, error) {
	u, err := s.access.Operator(ctx, "l3dp:factories:write")
	if err != nil {
		return 0, err
	}
	if in.Code == "" || len(in.Code) > 32 || strings.TrimSpace(in.Name) == "" || !recordStatus(in.Status) || in.Version < 0 ||
		!domain.ValidSFAddress(in.ContactName, in.ContactPhone, in.Province, in.City, in.District, in.Address) {
		return 0, domain.Invalid()
	}
	codes, err := normalizeFactoryProcesses(in.SupportedProcessCodes)
	if err != nil || in.MaxConcurrentOrders < 0 || in.MaxConcurrentOrders > 10000 {
		return 0, domain.Invalid()
	}
	encoded, err := json.Marshal(codes)
	if err != nil {
		return 0, domain.Invalid()
	}
	data := do.Factory{Name: in.Name, ContactName: in.ContactName, ContactPhone: in.ContactPhone, Province: in.Province, City: in.City, District: in.District, Address: in.Address, Status: in.Status, Remark: in.Remark, SupportedProcessCodes: string(encoded), MaxConcurrentOrders: in.MaxConcurrentOrders, UpdatedBy: u}
	if id == 0 {
		data.Code = in.Code
		data.CreatedBy = u
		n, err := dao.Factory.Ctx(ctx).Data(data).InsertAndGetId()
		if err != nil {
			return 0, domain.Database(err)
		}
		return n, nil
	}
	data.Version = gdb.Raw("version + 1")
	r, err := dao.Factory.Ctx(ctx).Where(do.Factory{Id: id, Code: in.Code, Version: in.Version}).Data(data).Update()
	if err = changed(r, err); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteFactory retains old order references and delegates soft-delete maintenance to GoFrame.
func (s *serviceImpl) DeleteFactory(ctx context.Context, id int64) error {
	if _, err := s.access.Operator(ctx, "l3dp:factories:write"); err != nil {
		return err
	}
	r, err := dao.Factory.Ctx(ctx).Where(do.Factory{Id: id}).Delete()
	return changed(r, err)
}

// SaveMaterial validates exact positive decimals before updating the versioned pricing source.
func (s *serviceImpl) SaveMaterial(ctx context.Context, id int64, in MaterialInput) (int64, error) {
	u, err := s.access.Operator(ctx, "l3dp:materials:write")
	if err != nil {
		return 0, err
	}
	if in.Code == "" || len(in.Code) > 32 || in.Name == "" || !recordStatus(in.Status) {
		return 0, domain.Invalid()
	}
	if err = validateMaterialDecimal(in.Density, 8); err != nil {
		return 0, err
	}
	if err = validateMaterialDecimal(in.PricePerGramFen, 10); err != nil {
		return 0, err
	}
	if in.PricingParams.WeightFactor == "" {
		in.PricingParams.WeightFactor = "1"
	}
	if _, err = domain.PositiveDecimal(in.PricingParams.WeightFactor); err != nil {
		return 0, err
	}
	if err = s.ownedFile(ctx, in.ImageFileID); err != nil {
		return 0, err
	}
	params, err := json.Marshal(in.PricingParams)
	if err != nil {
		return 0, domain.Invalid()
	}
	data := do.Material{Name: in.Name, ProcessCode: in.ProcessCode, Color: in.Color, ImageFileId: in.ImageFileID, Description: in.Description, DensityGCm3: in.Density, PricePerGramFen: in.PricePerGramFen, PricingParams: string(params), Sort: in.Sort, Status: in.Status, UpdatedBy: u}
	if id == 0 {
		data.Code = in.Code
		data.CreatedBy = u
		n, err := dao.Material.Ctx(ctx).Data(data).InsertAndGetId()
		if err != nil {
			return 0, domain.Database(err)
		}
		return n, nil
	}
	data.Version = gdb.Raw("version + 1")
	r, err := dao.Material.Ctx(ctx).Where(do.Material{Id: id, Version: in.Version, Code: in.Code}).Data(data).Update()
	if err = changed(r, err); err != nil {
		return 0, err
	}
	return id, nil
}

// validateMaterialDecimal rejects values PostgreSQL would round or overflow in numeric(p,6).
// Leading zeroes do not consume integer precision; the shared parser still bounds input length.
func validateMaterialDecimal(value string, integerDigits int) error {
	if _, err := domain.PositiveDecimal(value); err != nil {
		return err
	}
	whole, fraction, _ := strings.Cut(value, ".")
	if len(strings.TrimLeft(whole, "0")) > integerDigits || len(fraction) > 6 {
		return domain.Invalid()
	}
	return nil
}

// DeleteMaterial hides only the current catalog record; immutable order snapshots remain readable.
func (s *serviceImpl) DeleteMaterial(ctx context.Context, id int64) error {
	if _, err := s.access.Operator(ctx, "l3dp:materials:write"); err != nil {
		return err
	}
	r, err := dao.Material.Ctx(ctx).Where(do.Material{Id: id}).Delete()
	return changed(r, err)
}
