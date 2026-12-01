// This file constructs the insight controller from the shared operating-facts service.
package insight

import (
	"github.com/gogf/gf/v2/errors/gerror"

	api "lina-plugin-l3dp/backend/api/insight"
	service "lina-plugin-l3dp/backend/internal/service/insight"
)

// ControllerV1 delegates all data-scope checks and database aggregation to the injected service.
type ControllerV1 struct{ service service.Service }

// NewV1 rejects missing startup dependencies before any route can be bound.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service) (api.IInsightV1, error) {
	if s == nil {
		return nil, gerror.New("insight controller requires service")
	}
	return &ControllerV1{service: s}, nil
}
