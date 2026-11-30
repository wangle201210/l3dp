// This file injects the shared settlement service into the typed finance controller.
package finance

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/finance"
	service "lina-plugin-l3dp/backend/internal/service/finance"
)

// ControllerV1 owns no separate data scope or payment state.
type ControllerV1 struct{ service service.Service }

// NewV1 validates explicit startup injection.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service) (api.IFinanceV1, error) {
	if s == nil {
		return nil, gerror.New("finance controller requires service")
	}
	return &ControllerV1{service: s}, nil
}
