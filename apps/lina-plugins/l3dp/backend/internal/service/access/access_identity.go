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
	merchant, err := s.HasShopIdentity(ctx)
	if err != nil {
		return "", err
	}
	if merchant {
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

// platformPermissions is the fixed l3dp platform vocabulary; ordinary customer and merchant permissions are intentionally outside this business identity.
var platformPermissions = [...]authz.PermissionKey{
	"l3dp:platform:view",
	"l3dp:dashboard:read",
	"l3dp:shops:read", "l3dp:shops:write",
	"l3dp:factories:read", "l3dp:factories:write",
	"l3dp:materials:read", "l3dp:materials:write",
	"l3dp:customers:read",
	"l3dp:orders:read", "l3dp:orders:write", "l3dp:orders:review", "l3dp:orders:export",
	"l3dp:logistics:write",
	"l3dp:finance:read", "l3dp:finance:write", "l3dp:finance:pay",
	"l3dp:support:read", "l3dp:support:write",
	"l3dp:pricing:read", "l3dp:pricing:write",
}

// HasShopIdentity is independent from role evaluation so navigation may call it without re-entering authorization hooks.
func (s *serviceImpl) HasShopIdentity(ctx context.Context) (bool, error) {
	id, err := s.User(ctx)
	if err != nil {
		return false, err
	}
	found, err := dao.ShopUser.Ctx(ctx).Where(do.ShopUser{HostUserId: id, Status: domain.Active}).Exist()
	if err != nil {
		return false, domain.Database(err)
	}
	return found, nil
}

// Shop rejects current platform grants before reading the actor's explicit shop mapping; conflicting identities fail closed on both paths.
func (s *serviceImpl) Shop(ctx context.Context) (int64, error) {
	u, err := s.User(ctx)
	if err != nil {
		return 0, err
	}
	permissions, err := s.authz.BatchHasPermissions(ctx, platformPermissions[:])
	if err != nil {
		return 0, err
	}
	for _, key := range platformPermissions {
		allowed, known := permissions[key]
		if !known {
			return 0, domain.Unavailable(nil)
		}
		if allowed {
			return 0, domain.Denied()
		}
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
