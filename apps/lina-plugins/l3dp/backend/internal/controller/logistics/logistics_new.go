// This file injects the shared logistics service into generated controller methods.
package logistics

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/logistics"
	service "lina-plugin-l3dp/backend/internal/service/logistics"
)

// ControllerV1 delegates all business state and ownership to its shared service.
type ControllerV1 struct{ service service.Service }

// NewV1 validates explicit startup dependency injection.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service) (api.ILogisticsV1, error) {
	if s == nil {
		return nil, gerror.New("logistics controller requires service")
	}
	return &ControllerV1{service: s}, nil
}
