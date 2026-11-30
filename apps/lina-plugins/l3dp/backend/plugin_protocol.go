// This file binds externally signed protocol callbacks outside business JSON responses.

package backend

import (
	"github.com/gogf/gf/v2/net/ghttp"
	"io"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/pluginhost"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/payment"
	"net/http"
)

// protocolHandlers shares the startup graph; individual handlers never create dependencies.
type protocolHandlers struct {
	remote    integration.Service
	payments  payment.Service
	shipments logistics.Service
}

// registerProtocolRoutes keeps provider acknowledgements outside the host JSON-envelope middleware.
func registerProtocolRoutes(routes pluginhost.RouteRegistrar, remote integration.Service, payments payment.Service, shipments logistics.Service) {
	m := routes.Middlewares()
	h := protocolHandlers{remote: remote, payments: payments, shipments: shipments}
	routes.Group(routes.APIPrefix()+"/api/v1", func(g pluginhost.RouteGroup) {
		g.Middleware(m.NeverDoneCtx(), m.Ctx(), m.CORS(), m.RequestBodyLimit())
		g.POST("/callbacks/wechat/payment", h.payment)
		g.POST("/callbacks/wechat/refund", h.refund)
		g.POST("/callbacks/sf", h.shipment)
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

// payment authenticates WeChat's callback before changing any commercial state.
func (h protocolHandlers) payment(r *ghttp.Request) {
	body, err := callbackBody(r)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	result, err := h.remote.VerifyPayment(r.Context(), r.Header, body)
	if err == nil {
		err = h.payments.ApplyPayment(r.Context(), result)
	}
	if err != nil {
		logger.Warningf(r.Context(), "l3dp payment callback rejected: %v", err)
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	r.Response.WriteStatus(http.StatusNoContent)
}

// refund accepts only signed/decrypted original-payment refund facts.
func (h protocolHandlers) refund(r *ghttp.Request) {
	body, err := callbackBody(r)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	result, err := h.remote.VerifyRefund(r.Context(), r.Header, body)
	if err == nil {
		err = h.payments.ApplyRefund(r.Context(), result)
	}
	if err != nil {
		logger.Warningf(r.Context(), "l3dp refund callback rejected: %v", err)
		r.Response.WriteStatus(http.StatusBadRequest)
		return
	}
	r.Response.WriteStatus(http.StatusNoContent)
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
