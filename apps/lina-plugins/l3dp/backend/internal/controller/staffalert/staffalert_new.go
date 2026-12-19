// Package staffalert binds the authorized template and staff reminder settings routes.
package staffalert

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/staffalert"
	service "lina-plugin-l3dp/backend/internal/service/staffalert"
)

// ControllerV1 shares the service used by the scheduler.
type ControllerV1 struct{ service service.Service }

// NewV1 rejects missing startup dependencies.
// GoFrame CLI detection marker: func NewV1().
func NewV1(s service.Service) (api.IStaffalertV1, error) {
	if s == nil {
		return nil, gerror.New("missing staff alert service")
	}
	return &ControllerV1{service: s}, nil
}
