// This file selects a configured verifier by untrusted app ID. Each verifier checks the entire signed message.

package integration

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/integration/internal/protocol"
	"net/http"
)

// JSAPI selects the immutable second merchant client even when new authorization is disabled.
func (s *serviceImpl) JSAPI() Service {
	if s.jsapi == nil {
		return s
	}
	return s.jsapi
}

// callbackClient does not try another key after verification fails.
func (s *serviceImpl) callbackClient(body []byte) *protocol.Client {
	var envelope struct {
		AppID string `json:"appId"`
	}
	if s.jsapi != nil && json.Unmarshal(body, &envelope) == nil && s.jsapi.OwnsApplication(envelope.AppID) {
		return s.jsapi.Client
	}
	return s.Client
}

// VerifyPayment applies the selected application's payment signature policy.
func (s *serviceImpl) VerifyPayment(ctx context.Context, headers http.Header, body []byte) (PaymentResult, error) {
	return s.callbackClient(body).VerifyPayment(ctx, headers, body)
}

// VerifyRefund applies the same routing policy to original and assisted refunds.
func (s *serviceImpl) VerifyRefund(ctx context.Context, headers http.Header, body []byte) (RefundResult, error) {
	return s.callbackClient(body).VerifyRefund(ctx, headers, body)
}
