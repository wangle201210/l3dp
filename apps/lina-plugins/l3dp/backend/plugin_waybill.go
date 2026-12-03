// This file accepts signed SF cloud-print files with a separate bounded form budget and the exact provider acknowledgement.

package backend

import (
	"io"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

const (
	// waybillAccepted is the SF-defined string-valued success response, without the host API envelope.
	waybillAccepted = `{"success":"true","msg":""}`
	// waybillRejected never exposes request content, credentials or storage diagnostics.
	waybillRejected = `{"success":"false","msg":"Waybill not accepted"}`
)

// waybill never confirms a PDF before both protocol authentication and private persistence have succeeded.
func (h protocolHandlers) waybill(r *ghttp.Request) {
	r.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	r.Response.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" || r.ContentLength > integration.MaxWaybillCallbackBytes {
		r.Response.WriteStatus(http.StatusBadRequest, waybillRejected)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, integration.MaxWaybillCallbackBytes+1))
	if err != nil || len(body) > integration.MaxWaybillCallbackBytes {
		r.Response.WriteStatus(http.StatusBadRequest, waybillRejected)
		return
	}
	document, err := h.remote.VerifyWaybill(r.Context(), r.Header, body)
	if err != nil {
		r.Response.WriteStatus(http.StatusBadRequest, waybillRejected)
		return
	}
	if err = h.waybills.Receive(r.Context(), document); err != nil {
		logger.Warningf(r.Context(), "l3dp SF waybill persistence rejected: %v", err)
		r.Response.WriteStatus(http.StatusServiceUnavailable, waybillRejected)
		return
	}
	r.Response.WriteStatus(http.StatusOK, waybillAccepted)
}
