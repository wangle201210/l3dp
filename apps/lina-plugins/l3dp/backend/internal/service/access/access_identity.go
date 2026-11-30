// This file resolves host-authorized business actors and permanent customer identities.

package access

import (
	"context"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"strconv"
)

// User resolves only an authenticated, platform-scoped host account.
func (s *serviceImpl) User(ctx context.Context) (string, error) {
	u := s.biz.Current(ctx)
	if u.UserID <= 0 || u.TenantID != 0 {
		return "", domain.Denied()
	}
	return strconv.Itoa(u.UserID), nil
}

// Operator fails closed for role scopes not modeled by this single-platform business domain.
func (s *serviceImpl) Operator(ctx context.Context, permission string) (string, error) {
	id, err := s.User(ctx)
	if err != nil {
		return "", err
	}
	u := s.biz.Current(ctx)
	if u.DataScopeUnsupported || (u.DataScope != 1 && u.DataScope != 2) {
		return "", domain.Denied()
	}
	allowed, err := s.authz.HasPermission(ctx, authz.PermissionKey(permission))
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", domain.Denied()
	}
	return id, nil
}

// Customer safely converges concurrent first visits on the unique host user mapping.
func (s *serviceImpl) Customer(ctx context.Context) (int64, error) {
	u, err := s.User(ctx)
	if err != nil {
		return 0, err
	}
	if _, err = dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: u}).OnConflict(dao.Customer.Columns().HostUserId).InsertIgnore(); err != nil {
		return 0, domain.Database(err)
	}
	var row *entity.Customer
	if err = dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: u}).Scan(&row); err != nil {
		return 0, domain.Database(err)
	}
	if row == nil {
		return 0, domain.NotFound()
	}
	return row.Id, nil
}

// RegisteredCustomer enforces the business onboarding boundary independently of host account creation or role assignment.
func (s *serviceImpl) RegisteredCustomer(ctx context.Context) (int64, error) {
	u, err := s.User(ctx)
	if err != nil {
		return 0, err
	}
	var row *entity.Customer
	if err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: u}).Scan(&row); err != nil {
		return 0, domain.Database(err)
	}
	if row == nil || row.RegisteredAt == nil {
		return 0, domain.RegistrationRequired()
	}
	return row.Id, nil
}

// Shop reads only the actor's explicit business mapping; host role permissions never imply another shop.
func (s *serviceImpl) Shop(ctx context.Context) (int64, error) {
	u, err := s.User(ctx)
	if err != nil {
		return 0, err
	}
	allowed, err := s.authz.HasPermission(ctx, authz.PermissionKey("l3dp:shop:view"))
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, domain.Denied()
	}
	var row *entity.ShopUser
	if err = dao.ShopUser.Ctx(ctx).Where(do.ShopUser{HostUserId: u, Status: domain.Active}).Scan(&row); err != nil {
		return 0, domain.Database(err)
	}
	if row == nil {
		return 0, domain.NotFound()
	}
	return row.ShopId, nil
}
