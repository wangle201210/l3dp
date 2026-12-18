// Package access intersects host authentication and permissions with plugin-owned customer and shop identity.
package access

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
)

// Service resolves identities from the official host context; no caller-controlled IDs are trusted.
type Service interface {
	// Operator requires a platform permission and whole-platform data range and rejects active shop identities; unsupported scopes fail closed.
	Operator(ctx context.Context, permission string) (string, error)
	// User returns the authenticated host identity in the public user-domain string representation.
	User(ctx context.Context) (string, error)
	// Customer reads the current mobile customer's profile and creates it only on first access; platform/merchant identities are denied and shop attribution never changes.
	Customer(ctx context.Context) (int64, error)
	// RegisteredCustomer requires an ordinary mobile customer identity and explicit registration confirmation; it never creates a profile or grants host roles.
	RegisteredCustomer(ctx context.Context) (int64, error)
	// HasShopIdentity checks only the current authenticated platform user's active business mapping; it never queries platform permissions or calls Shop/Operator, avoiding navigation recursion. False means no active mapping; authentication/database failures return an error.
	HasShopIdentity(ctx context.Context) (bool, error)
	// Shop requires shop permission and an active mapping while refusing any effective l3dp platform permission; unrelated host roles are not mutually exclusive.
	Shop(ctx context.Context) (int64, error)
}

// serviceImpl uses the host-owned business-context instance injected at plugin registration.
type serviceImpl struct {
	biz   bizctxcap.Service
	authz authz.Service
}

var _ Service = (*serviceImpl)(nil)

// New rejects missing host context at construction time.
func New(biz bizctxcap.Service, authorization authz.Service) (Service, error) {
	if biz == nil || authorization == nil {
		return nil, gerror.New("printing access requires host business context and authorization")
	}
	return &serviceImpl{biz: biz, authz: authorization}, nil
}
