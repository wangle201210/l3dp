// This file constructs the model controller using the startup-owned modeling service.
package modeling

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/modeling"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// ControllerV1 delegates model ownership, processing and exact quotations to the model domain.
type ControllerV1 struct{ service service.Service }

// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
// NewV1 validates the service dependency before routes are registered.
func NewV1(s service.Service) (api.IModelingV1, error) {
	if s == nil {
		return nil, gerror.New("model controller requires modeling service")
	}
	return &ControllerV1{service: s}, nil
}
