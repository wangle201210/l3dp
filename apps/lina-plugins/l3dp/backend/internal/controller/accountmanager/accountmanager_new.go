// This file injects the shared account manager owner into the generated typed route surface.
package accountmanager

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/accountmanager"
	service "lina-plugin-l3dp/backend/internal/service/accountmanager"
)

// ControllerV1 delegates authorization, publication and versioning to its startup-shared service.
type ControllerV1 struct{ service service.Service }

// NewV1 rejects missing runtime dependencies before binding routes.
// GoFrame CLI detection marker: func NewV1().
func NewV1(s service.Service) (api.IAccountmanagerV1, error) {
	if s == nil {
		return nil, gerror.New("account manager controller requires shared service")
	}
	return &ControllerV1{service: s}, nil
}
