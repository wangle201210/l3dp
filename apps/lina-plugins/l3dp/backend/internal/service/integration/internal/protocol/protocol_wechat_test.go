// This file validates real JSAPI v3 wire signatures, full refunds, OAuth and authenticated AES-GCM notifications.

package protocol

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestTransportTimeoutAndContext proves the configured HTTP deadline and caller cancellation both stop real pending requests.
func TestTransportTimeoutAndContext(t *testing.T) {
	f := newProviderFixture(t)
	f.config.Timeout = 25 * time.Millisecond
	client := f.client(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			w.WriteHeader(http.StatusGatewayTimeout)
		}
	})
	started := time.Now()
	if _, err := client.WechatOAuthIdentity(t.Context(), "code"); err == nil || time.Since(started) > 500*time.Millisecond {
		t.Fatalf("provider timeout was not enforced: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.WechatOAuthIdentity(ctx, "code"); err == nil {
		t.Fatal("cancelled caller context was ignored")
	}
}

// TestWechatJSAPIProtocol verifies each request and provider response instead of substituting successful interface stubs.
func TestWechatJSAPIProtocol(t *testing.T) {
	f := newProviderFixture(t)
	var calls int
	client := f.client(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/sns/oauth2/access_token" {
			q := r.URL.Query()
			if q.Get("appid") != "wx-app" || q.Get("secret") != "identity-secret" || q.Get("code") != "login-code" || q.Get("grant_type") != "authorization_code" {
				t.Errorf("wrong OAuth request: %v", q)
			}
			f.respondWechat(w, http.StatusOK, `{"openid":"openid-1","unionid":"unionid-1","access_token":"must-not-leak","scope":"snsapi_base"}`)
			return
		}
		body := f.verifyRequest(r)
		switch r.Method + " " + r.URL.Path {
		case "POST /v3/pay/transactions/jsapi":
			var request struct {
				AppID  string   `json:"appid"`
				Number string   `json:"out_trade_no"`
				Notify string   `json:"notify_url"`
				Amount wxAmount `json:"amount"`
				Payer  struct {
					OpenID string `json:"openid"`
				} `json:"payer"`
			}
			if json.Unmarshal(body, &request) != nil || request.AppID != "wx-app" || request.Number != "PAY00001" || request.Amount.Total != 1234 || request.Payer.OpenID != "openid-1" || request.Notify != f.config.Wechat.PaymentNotifyURL {
				t.Errorf("unexpected JSAPI payload: %s", body)
			}
			f.respondWechat(w, http.StatusOK, `{"prepay_id":"actual-provider-prepay"}`)
		case "GET /v3/pay/transactions/out-trade-no/PAY00001":
			if r.URL.Query().Get("mchid") != "merchant-1" {
				t.Error("missing query merchant")
			}
			f.respondWechat(w, http.StatusOK, `{"appid":"wx-app","mchid":"merchant-1","out_trade_no":"PAY00001","trade_state":"SUCCESS","transaction_id":"wx-transaction","success_time":"2026-11-30T18:00:00+08:00","amount":{"total":1234,"currency":"CNY"}}`)
		case "POST /v3/pay/transactions/out-trade-no/PAY00001/close":
			f.respondWechat(w, http.StatusNoContent, "")
		case "POST /v3/refund/domestic/refunds":
			var request struct {
				Amount wxAmount `json:"amount"`
			}
			if json.Unmarshal(body, &request) != nil || request.Amount.Total != 1234 || request.Amount.Refund != 1234 {
				t.Errorf("refund must be full original amount: %s", body)
			}
			f.respondWechat(w, http.StatusOK, `{"out_trade_no":"PAY00001","out_refund_no":"REF00001","status":"PROCESSING","refund_id":"wx-refund","amount":{"total":1234,"refund":1234,"currency":"CNY"}}`)
		case "GET /v3/refund/domestic/refunds/REF00001":
			f.respondWechat(w, http.StatusOK, `{"out_trade_no":"PAY00001","out_refund_no":"REF00001","status":"SUCCESS","refund_id":"wx-refund","success_time":"2026-11-30T19:00:00+08:00","amount":{"total":1234,"refund":1234,"currency":"CNY"}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			f.respondWechat(w, http.StatusNotFound, `{}`)
		}
	})
	identity, err := client.WechatOAuthIdentity(t.Context(), "login-code")
	if err != nil || identity.OpenID != "openid-1" || identity.UnionID != "unionid-1" {
		t.Fatalf("identity: %+v %v", identity, err)
	}
	created, err := client.CreatePayment(t.Context(), PaymentRequest{Channel: "jsapi", Number: "PAY00001", OpenID: identity.OpenID, AmountFen: 1234, Description: "3D打印"})
	if err != nil || created.PrepayID != "actual-provider-prepay" {
		t.Fatalf("create: %+v %v", created, err)
	}
	p := created.Parameters
	signature, err := base64.StdEncoding.DecodeString(p["paySign"])
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(p["appId"] + "\n" + p["timeStamp"] + "\n" + p["nonceStr"] + "\n" + p["package"] + "\n"))
	if p["signType"] != "RSA" || rsa.VerifyPKCS1v15(&f.merchant.PublicKey, crypto.SHA256, hash[:], signature) != nil {
		t.Fatal("invalid client JSAPI invocation signature")
	}
	paid, err := client.QueryPayment(t.Context(), "PAY00001")
	if err != nil || paid.State != "success" || paid.AmountFen != 1234 || paid.TransactionID != "wx-transaction" || paid.PaidAt.IsZero() {
		t.Fatalf("payment query: %+v %v", paid, err)
	}
	if err = client.ClosePayment(t.Context(), "PAY00001"); err != nil {
		t.Fatal(err)
	}
	refund, err := client.Refund(t.Context(), RefundRequest{Number: "REF00001", PaymentNumber: "PAY00001", AmountFen: 1234, Reason: "审核不通过"})
	if err != nil || refund.State != "processing" {
		t.Fatalf("refund: %+v %v", refund, err)
	}
	refund, err = client.QueryRefund(t.Context(), "REF00001")
	if err != nil || refund.State != "success" || refund.AmountFen != 1234 || refund.RefundedAt.IsZero() || calls != 6 {
		t.Fatalf("refund query: %+v %v calls=%d", refund, err, calls)
	}
}

// TestWechatNotifications proves signature, AEAD, merchant identity and exact original full amounts before accepting a callback.
func TestWechatNotifications(t *testing.T) {
	f := newProviderFixture(t)
	client := f.client(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	payment := wxPayment{AppID: "wx-app", MerchantID: "merchant-1", Number: "PAY00001", State: "SUCCESS", TransactionID: "wx-transaction", SuccessTime: "2026-11-30T18:00:00+08:00", Amount: wxAmount{Total: 1234, Currency: "CNY"}}
	body, headers := f.notification("transaction", "TRANSACTION.SUCCESS", payment)
	actual, err := client.VerifyPayment(t.Context(), headers, body)
	if err != nil || actual.State != "success" || actual.AmountFen != 1234 {
		t.Fatalf("payment notification: %+v %v", actual, err)
	}
	refund := wxRefund{MerchantID: "merchant-1", Number: "REF00001", PaymentNumber: "PAY00001", NotifyState: "SUCCESS", RefundID: "wx-refund", SuccessTime: "2026-11-30T19:00:00+08:00", Amount: wxAmount{Total: 1234, Refund: 1234, Currency: "CNY"}}
	refundBody, refundHeaders := f.notification("refund", "REFUND.SUCCESS", refund)
	returned, err := client.VerifyRefund(t.Context(), refundHeaders, refundBody)
	if err != nil || returned.State != "success" || returned.PaymentNumber != "PAY00001" {
		t.Fatalf("refund notification: %+v %v", returned, err)
	}
	for _, test := range []string{"tampered-body", "bad-signature", "unknown-key", "stale-timestamp", "wrong-merchant", "wrong-resource", "invalid-aead", "missing-headers"} {
		t.Run(test, func(t *testing.T) {
			data, h := f.notification("transaction", "TRANSACTION.SUCCESS", payment)
			switch test {
			case "tampered-body":
				data = append(data, ' ')
			case "bad-signature":
				h.Set("Wechatpay-Signature", base64.StdEncoding.EncodeToString(make([]byte, 256)))
			case "unknown-key":
				h.Set("Wechatpay-Serial", "attacker-key")
			case "stale-timestamp":
				h.Set("Wechatpay-Timestamp", "100")
			case "wrong-merchant":
				wrong := payment
				wrong.MerchantID = "another-merchant"
				data, h = f.notification("transaction", "TRANSACTION.SUCCESS", wrong)
			case "wrong-resource":
				data, h = f.notification("refund", "REFUND.SUCCESS", refund)
			case "invalid-aead":
				var envelope resourceEnvelope
				if err = json.Unmarshal(data, &envelope); err != nil {
					t.Fatal(err)
				}
				envelope.Resource.Ciphertext = base64.StdEncoding.EncodeToString([]byte("not-valid-aead"))
				data, err = json.Marshal(envelope)
				if err != nil {
					t.Fatal(err)
				}
				h = f.signedHeaders(data)
			case "missing-headers":
				h = make(http.Header)
			}
			if _, verifyErr := client.VerifyPayment(t.Context(), h, data); verifyErr == nil {
				t.Fatal("untrusted payment notification accepted")
			}
		})
	}
	refund.Amount.Refund = 1200
	refundBody, refundHeaders = f.notification("refund", "REFUND.SUCCESS", refund)
	if _, err = client.VerifyRefund(t.Context(), refundHeaders, refundBody); err == nil {
		t.Fatal("partial refund unexpectedly accepted by the full-refund contract")
	}
}

// TestWechatRejectsProviderErrors covers signed business failures, unsigned responses and changed order identities.
func TestWechatRejectsProviderErrors(t *testing.T) {
	for _, scenario := range []string{"http-error", "unsigned", "wrong-order", "malformed"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				f.verifyRequest(r)
				switch scenario {
				case "http-error":
					f.respondWechat(w, http.StatusBadRequest, `{"code":"ORDER_NOT_EXIST"}`)
				case "unsigned":
					w.WriteHeader(http.StatusOK)
				case "wrong-order":
					f.respondWechat(w, http.StatusOK, `{"appid":"wx-app","mchid":"merchant-1","out_trade_no":"another-order","trade_state":"NOTPAY","amount":{"total":1234,"currency":"CNY"}}`)
				case "malformed":
					f.respondWechat(w, http.StatusOK, `invalid`)
				}
			})
			if _, err := client.QueryPayment(t.Context(), "PAY00001"); err == nil {
				t.Fatal("invalid provider response accepted")
			}
		})
	}
}

// TestMissingCredentialsAndTimeout proves unavailable integrations never simulate success and transport errors do not leak the app secret.
func TestMissingCredentialsAndTimeout(t *testing.T) {
	client, err := New(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.WechatOAuthIdentity(t.Context(), "code"); err == nil {
		t.Fatal("missing identity credentials accepted")
	}
	if _, err = client.CreatePayment(t.Context(), PaymentRequest{Channel: "jsapi", Number: "PAY00001", OpenID: "user", AmountFen: 1, Description: "print"}); err == nil {
		t.Fatal("missing payment credentials accepted")
	}
	if _, err = client.VerifyPayment(t.Context(), make(http.Header), []byte(`{}`)); err == nil {
		t.Fatal("missing callback verification accepted")
	}
	f := newProviderFixture(t)
	serverClient := &http.Client{Timeout: time.Millisecond}
	f.config.Wechat.IdentityBaseURL = "http://127.0.0.1:1"
	client, err = New(f.config, serverClient)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.WechatOAuthIdentity(t.Context(), "code"); err == nil || strings.Contains(err.Error(), "identity-secret") || strings.Contains(err.Error(), "secret=") {
		t.Fatalf("transport failure missing or leaked credentials: %v", err)
	}
}
