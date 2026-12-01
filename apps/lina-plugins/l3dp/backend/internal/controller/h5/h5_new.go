// Package h5 adapts the stable public entry to the current plugin H5 publication.
package h5

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/h5"
	"lina-plugin-l3dp/backend/internal/service/wxauth"
)

// ControllerV1 owns only the stable anonymous H5 redirect.
type ControllerV1 struct{ service wxauth.Service }

// NewV1 injects the startup-owned OAuth/publication service.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s wxauth.Service) (api.IH5V1, error) {
	if s == nil {
		return nil, gerror.New("H5 entry requires publication service")
	}
	return &ControllerV1{service: s}, nil
}
