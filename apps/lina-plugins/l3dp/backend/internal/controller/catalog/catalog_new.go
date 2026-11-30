// This file constructs the typed catalog controller from a shared business service.
package catalog

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/catalog"
	service "lina-plugin-l3dp/backend/internal/service/catalog"
	"lina-plugin-l3dp/backend/internal/service/shopcode"
)

// ControllerV1 delegates authorization and transactional behavior to the catalog service.
type ControllerV1 struct {
	service service.Service
	codes   shopcode.Service
}

// NewV1 validates the shared service dependency before registering routes.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service, codes shopcode.Service) (api.ICatalogV1, error) {
	if s == nil || codes == nil {
		return nil, gerror.New("catalog controller requires service")
	}
	return &ControllerV1{service: s, codes: codes}, nil
}
