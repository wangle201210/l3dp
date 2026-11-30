// This file constructs the support controller from the shared business service.
package support

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/support"
	service "lina-plugin-l3dp/backend/internal/service/support"
)

// ControllerV1 delegates scoped business operations without creating runtime services.
type ControllerV1 struct{ service service.Service }

// NewV1 validates the shared support dependency.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service) (api.ISupportV1, error) {
	if s == nil {
		return nil, gerror.New("support controller requires service")
	}
	return &ControllerV1{service: s}, nil
}
