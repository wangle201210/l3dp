// This file binds externally signed protocol callbacks outside business JSON responses.

package backend

import (
	"encoding/json"
	"github.com/gogf/gf/v2/net/ghttp"
	"io"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/waybills"
	"net/http"
)

// notificationKind is used only to choose the verifier; its value is untrusted until that verifier succeeds.
type notificationKind string

const (
	notificationPay    notificationKind = "pay"
	notificationRefund notificationKind = "refund"
)

// protocolHandlers shares the startup graph; individual handlers never create dependencies.
type protocolHandlers struct {
	remote    integration.Service
	payments  payment.Service
	shipments logistics.Service
	waybills  waybills.Service
}

// registerProtocolRoutes keeps provider acknowledgements outside the host JSON-envelope middleware.
func registerProtocolRoutes(routes pluginhost.RouteRegistrar, remote integration.Service, payments payment.Service, shipments logistics.Service, labels waybills.Service) {
	m := routes.Middlewares()
	h := protocolHandlers{remote: remote, payments: payments, shipments: shipments, waybills: labels}
	routes.Group(routes.APIPrefix()+"/api/v1", func(g pluginhost.RouteGroup) {
		g.Middleware(m.NeverDoneCtx(), m.Ctx(), m.CORS(), m.RequestBodyLimit())
		g.POST("/callbacks/sanrun", h.sanrun)
		g.POST("/callbacks/sf", h.shipment)
	})
	// Cloud-print forms have their own strict 24MiB transport limit; the host's default form limit is 8MiB.
	// Keep the existing payment and route callbacks on their smaller original budgets.
	routes.Group(routes.APIPrefix()+"/api/v1", func(g pluginhost.RouteGroup) {
		g.Middleware(m.NeverDoneCtx(), m.Ctx())
		g.POST("/callbacks/sf-waybills", h.waybill)
	})
}

// callbackBody enforces a protocol-specific limit in addition to the host request limit.
func callbackBody(r *ghttp.Request) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(body) > 1024*1024 {
		return nil, domain.Invalid()
	}
	return body, nil
}

// sanrun uses untrusted orderType only for dispatch; each branch verifies every signed field before applying facts.
// Gateway acknowledgements are plain text and sent only after the local transaction or assisted-refund warning succeeds.
func (h protocolHandlers) sanrun(r *ghttp.Request) {
	body, err := callbackBody(r)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	var envelope struct {
		OrderType notificationKind `json:"orderType"`
	}
	if err = json.Unmarshal(body, &envelope); err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	switch envelope.OrderType {
	case notificationPay:
		var result integration.PaymentResult
		result, err = h.remote.VerifyPayment(r.Context(), r.Header, body)
		if err == nil {
			err = h.payments.ApplyPayment(r.Context(), result)
		}
	case notificationRefund:
		var result integration.RefundResult
		result, err = h.remote.VerifyRefund(r.Context(), r.Header, body)
		if err == nil {
			err = h.payments.ApplyRefund(r.Context(), result)
		}
	default:
		err = domain.Invalid()
	}
	if err != nil {
		logger.Warningf(r.Context(), "l3dp Sanrun callback rejected: %v", err)
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	r.Response.WriteStatus(http.StatusOK, "SUCCESS")
}

// shipment fails closed unless an account-specific SF callback contract authenticates the input.
func (h protocolHandlers) shipment(r *ghttp.Request) {
	body, err := callbackBody(r)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	result, err := h.remote.VerifyShipment(r.Context(), r.Header, body)
	if err == nil {
		err = h.shipments.Apply(r.Context(), result)
	}
	if err != nil {
		r.Response.WriteStatus(http.StatusUnauthorized)
		return
	}
	r.Response.WriteStatus(http.StatusNoContent)
}
