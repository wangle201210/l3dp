// This file verifies unified callback dispatch, authenticated-before-apply ordering and the gateway's exact text acknowledgement.

package backend

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/payment"
)

// callbackProtocol exercises only raw-route dispatch; cryptography is verified by the protocol owner's wire tests.
type callbackProtocol struct {
	integration.Service
	verifyErr error
	verified  string
}

func (s *callbackProtocol) VerifyPayment(context.Context, http.Header, []byte) (integration.PaymentResult, error) {
	s.verified = "pay"
	return integration.PaymentResult{Number: "P-fixture", State: string(domain.Success), AmountFen: 2700, TransactionID: "gateway-fixture"}, s.verifyErr
}

func (s *callbackProtocol) VerifyRefund(context.Context, http.Header, []byte) (integration.RefundResult, error) {
	s.verified = "refund"
	return integration.RefundResult{Number: "R-fixture", PaymentID: "gateway-fixture", State: string(domain.Success), AmountFen: 2700, RefundID: "gateway-refund"}, s.verifyErr
}

// callbackPayments records the trusted service boundary and can simulate transactional persistence failure.
type callbackPayments struct {
	payment.Service
	applied  string
	applyErr error
}

func (s *callbackPayments) ApplyPayment(context.Context, integration.PaymentResult) error {
	s.applied = "pay"
	return s.applyErr
}

func (s *callbackPayments) ApplyRefund(context.Context, integration.RefundResult) error {
	s.applied = "refund"
	return s.applyErr
}

// TestSanrunCallbackAcknowledgement never treats malformed, unauthenticated or uncommitted input as an accepted notification.
func TestSanrunCallbackAcknowledgement(t *testing.T) {
	for _, scenario := range []struct {
		name, body, branch  string
		verifyErr, applyErr error
		accepted            bool
	}{
		{name: "pay", body: `{"orderType":"pay"}`, branch: "pay", accepted: true},
		{name: "refund", body: `{"orderType":"refund"}`, branch: "refund", accepted: true},
		{name: "unknown-type", body: `{"orderType":"withdraw"}`},
		{name: "malformed", body: `{`},
		{name: "oversized", body: strings.Repeat("x", 1024*1024+1)},
		{name: "bad-signature", body: `{"orderType":"pay"}`, branch: "pay", verifyErr: domain.Denied()},
		{name: "persistence-failure", body: `{"orderType":"refund"}`, branch: "refund", applyErr: domain.Unavailable(nil)},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			remote := &callbackProtocol{verifyErr: scenario.verifyErr}
			payments := &callbackPayments{applyErr: scenario.applyErr}
			h := protocolHandlers{remote: remote, payments: payments}
			server := ghttp.GetServer("sanrun-callback-" + rand.Text())
			server.SetAddr("127.0.0.1:0")
			server.SetDumpRouterMap(false)
			server.Group("/x/l3dp/api/v1", func(g *ghttp.RouterGroup) { g.POST("/callbacks/sanrun", h.sanrun) })
			if err := server.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := server.Shutdown(); err != nil {
					t.Error(err)
				}
			})
			r := httptest.NewRequest(http.MethodPost, "/x/l3dp/api/v1/callbacks/sanrun", strings.NewReader(scenario.body)).WithContext(t.Context())
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			server.ServeHTTP(w, r)
			if remote.verified != scenario.branch {
				t.Fatalf("wrong verifier branch %q", remote.verified)
			}
			if scenario.accepted {
				if w.Code != http.StatusOK || w.Body.String() != "SUCCESS" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") || payments.applied != scenario.branch {
					t.Fatalf("gateway acknowledgement violated: %d %s %+v", w.Code, w.Body.String(), w.Header())
				}
			} else {
				if w.Code >= 200 && w.Code < 300 || w.Body.String() == "SUCCESS" {
					t.Fatalf("rejected callback acknowledged: %d %s", w.Code, w.Body.String())
				}
				if scenario.verifyErr != nil && payments.applied != "" {
					t.Fatal("unverified input reached financial state")
				}
			}
		})
	}
}
