// This file verifies the published startup seam fails closed and preserves owner-provided shared instances.

package extidcap

import (
	"testing"

	"lina-core/pkg/plugin/capability/usercap"
)

// serviceTestUsers provides a nonnil host capability without invoking unrelated operations.
type serviceTestUsers struct{ usercap.Service }

// serviceTestDomain identifies the exact instance returned by the owner factory.
type serviceTestDomain struct{ Service }

// TestResolveService verifies unavailable dependencies never produce an independently constructed service.
func TestResolveService(t *testing.T) {
	serviceFactoryMu.RLock()
	old := serviceFactory
	serviceFactoryMu.RUnlock()
	t.Cleanup(func() { BindServiceFactory(old) })
	BindServiceFactory(nil)
	if _, err := ResolveService(serviceTestUsers{}); err == nil {
		t.Fatal("missing owner factory accepted")
	}
	shared := &serviceTestDomain{}
	BindServiceFactory(func(u usercap.Service) (Service, error) {
		if u == nil {
			t.Fatal("nil host users forwarded")
		}
		return shared, nil
	})
	if _, err := ResolveService(nil); err == nil {
		t.Fatal("missing host dependency accepted")
	}
	first, err := ResolveService(serviceTestUsers{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := ResolveService(serviceTestUsers{})
	if err != nil {
		t.Fatal(err)
	}
	if first != shared || second != shared {
		t.Fatal("owner shared instance was replaced")
	}
}
