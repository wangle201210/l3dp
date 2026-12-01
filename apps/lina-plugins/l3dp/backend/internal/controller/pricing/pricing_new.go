// This file constructs policy routes with one explicitly injected configuration service.
package pricing

import (
	"github.com/gogf/gf/v2/errors/gerror"

	api "lina-plugin-l3dp/backend/api/pricing"
	service "lina-plugin-l3dp/backend/internal/service/pricing"
)

// ControllerV1 forwards authorization and conditional persistence to the shared pricing service.
type ControllerV1 struct{ service service.Service }

// NewV1 rejects a missing pricing graph before HTTP binding.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service) (api.IPricingV1, error) {
	if s == nil {
		return nil, gerror.New("pricing controller requires service")
	}
	return &ControllerV1{service: s}, nil
}
