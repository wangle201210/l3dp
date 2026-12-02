// This file labels the host operation invoking source-plugin menu filters.
// Purpose is presentation context, not authorization, and preserves existing callbacks.

package pluginhost

import "context"

// MenuFilterPurpose identifies the host operation that invokes a menu-filter callback.
type MenuFilterPurpose string

const (
	// MenuFilterPurposeNavigation identifies menu listing and route projection.
	MenuFilterPurposeNavigation MenuFilterPurpose = "navigation"
	// MenuFilterPurposePermission identifies permission snapshots and assignable role menus.
	MenuFilterPurposePermission MenuFilterPurpose = "permission"
)

// menuFilterPurposeContextKey keeps purpose metadata private to this published context contract.
type menuFilterPurposeContextKey struct{}

// WithMenuFilterPurpose labels a child context for one host filter operation.
// It does not change the parent request context or grant any permission.
func WithMenuFilterPurpose(ctx context.Context, purpose MenuFilterPurpose) context.Context {
	return context.WithValue(ctx, menuFilterPurposeContextKey{}, purpose)
}

// MenuFilterPurposeFromContext reports why the host is invoking a menu filter.
// Unmarked contexts default to navigation for existing direct callback callers.
// Plugins must continue to enforce business authorization independently of this label.
func MenuFilterPurposeFromContext(ctx context.Context) MenuFilterPurpose {
	if purpose, ok := ctx.Value(menuFilterPurposeContextKey{}).(MenuFilterPurpose); ok && purpose == MenuFilterPurposePermission {
		return purpose
	}
	return MenuFilterPurposeNavigation
}
