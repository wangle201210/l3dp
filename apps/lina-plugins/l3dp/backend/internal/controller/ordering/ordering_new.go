// This file injects the shared ordering service into generated controller methods.
package ordering

import (
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/storagecap"
	api "lina-plugin-l3dp/backend/api/ordering"
	service "lina-plugin-l3dp/backend/internal/service/ordering"
)

// ControllerV1 delegates all business state and ownership to its shared service.
type ControllerV1 struct {
	service service.Service
	storage storagecap.Service
}

// NewV1 validates explicit startup dependency injection.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service, storage storagecap.Service) (api.IOrderingV1, error) {
	if s == nil || storage == nil {
		return nil, gerror.New("ordering controller requires service")
	}
	return &ControllerV1{service: s, storage: storage}, nil
}
