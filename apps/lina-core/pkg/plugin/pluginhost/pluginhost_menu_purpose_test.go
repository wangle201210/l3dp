// This file verifies menu-filter purposes are scoped to an operation, never to a shared request.

package pluginhost

import "testing"

// TestMenuFilterPurposeIsolation verifies nested permission operations leave parent navigation unchanged.
func TestMenuFilterPurposeIsolation(t *testing.T) {
	parent := t.Context()
	if got := MenuFilterPurposeFromContext(parent); got != MenuFilterPurposeNavigation {
		t.Fatalf("default purpose=%s", got)
	}
	permission := WithMenuFilterPurpose(parent, MenuFilterPurposePermission)
	if got := MenuFilterPurposeFromContext(permission); got != MenuFilterPurposePermission {
		t.Fatalf("permission purpose=%s", got)
	}
	navigation := WithMenuFilterPurpose(permission, MenuFilterPurposeNavigation)
	if got := MenuFilterPurposeFromContext(navigation); got != MenuFilterPurposeNavigation {
		t.Fatalf("nested navigation purpose=%s", got)
	}
	if got := MenuFilterPurposeFromContext(parent); got != MenuFilterPurposeNavigation {
		t.Fatalf("parent request purpose changed: %s", got)
	}
	if got := MenuFilterPurposeFromContext(permission); got != MenuFilterPurposePermission {
		t.Fatalf("permission operation purpose changed: %s", got)
	}
}
