// This file exposes startup injection of the owner's shared identity domain without importing its private implementation.

package extidcap

import (
	"sync"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/usercap"
)

// ServiceFactory is bound once by the identity owner; the owner retains responsibility for shared-instance lifetime.
type ServiceFactory func(usercap.Service) (Service, error)

var (
	serviceFactoryMu sync.RWMutex
	serviceFactory   ServiceFactory
)

// BindServiceFactory publishes the owner's shared domain constructor during static plugin registration.
func BindServiceFactory(factory ServiceFactory) {
	serviceFactoryMu.Lock()
	defer serviceFactoryMu.Unlock()
	serviceFactory = factory
}

// ResolveService supplies the shared identity domain for explicit source-plugin startup injection.
// Callers must declare the owner dependency and validate enablement; HTTP access is never granted by this function.
func ResolveService(users usercap.Service) (Service, error) {
	serviceFactoryMu.RLock()
	factory := serviceFactory
	serviceFactoryMu.RUnlock()
	if factory == nil || users == nil {
		return nil, gerror.New("external identity domain is unavailable")
	}
	return factory(users)
}
