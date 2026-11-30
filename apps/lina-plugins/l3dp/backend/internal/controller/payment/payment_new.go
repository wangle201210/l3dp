// This file injects the shared payment service into generated controller methods.
package payment

import (
	"github.com/gogf/gf/v2/errors/gerror"
	api "lina-plugin-l3dp/backend/api/payment"
	orders "lina-plugin-l3dp/backend/internal/service/ordering"
	service "lina-plugin-l3dp/backend/internal/service/payment"
)

// ControllerV1 delegates all business state and ownership to its shared service.
type ControllerV1 struct {
	service service.Service
	orders  orders.Service
}

// NewV1 validates explicit startup dependency injection.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(s service.Service, o orders.Service) (api.IPaymentV1, error) {
	if s == nil {
		return nil, gerror.New("payment controller requires service")
	}
	return &ControllerV1{service: s, orders: o}, nil
}
