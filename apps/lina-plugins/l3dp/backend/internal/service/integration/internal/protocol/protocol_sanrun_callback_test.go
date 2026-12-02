// This file independently signs string-only notifications and verifies routing, integer fen, unknown-field coverage and refund correlation.
package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// signedNotification follows the public callback algorithm without calling production helpers.
func signedNotification(t *testing.T, fields map[string]string) []byte {
	t.Helper()
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if k != "sign" && v != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+fields[k])
	}
	m := hmac.New(sha256.New, []byte("sign-secret"))
	m.Write([]byte(strings.Join(parts, "&")))
	fields["sign"] = hex.EncodeToString(m.Sum(nil))
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func notificationFields(kind string) map[string]string {
	f := map[string]string{"orderType": kind, "orderId": "P-gateway", "mchOrderNo": "PAY0001", "appId": "A-app", "mchNo": "M-merchant", "amount": "1234", "state": "success", "errCode": "", "futureField": "spaces and &= 中文"}
	if kind == "refund" {
		f["orderId"] = "R-gateway"
		f["mchOrderNo"] = "REF0001"
		f["payOrderId"] = "P-gateway"
	}
	return f
}
func callbackClient(t *testing.T) *Client {
	t.Helper()
	f := newProviderFixture(t)
	return f.client(func(http.ResponseWriter, *http.Request) {
		t.Error("notification verifier must not make a remote HTTP call")
	})
}
func TestSanrunSignedNotifications(t *testing.T) {
	c := callbackClient(t)
	pay := notificationFields("pay")
	v, err := c.VerifyPayment(t.Context(), nil, signedNotification(t, pay))
	if err != nil || v.Number != "PAY0001" || v.TransactionID != "P-gateway" || v.AmountFen != 1234 || v.PaidAt.IsZero() {
		t.Fatalf("payment %+v %v", v, err)
	}
	refund := notificationFields("refund")
	r, err := c.VerifyRefund(t.Context(), nil, signedNotification(t, refund))
	if err != nil || r.Number != "REF0001" || r.PaymentID != "P-gateway" || r.PaymentNumber != "" || r.RefundID != "R-gateway" || r.AmountFen != 1234 || r.RefundedAt.IsZero() {
		t.Fatalf("refund %+v %v", r, err)
	}
	if _, err = c.VerifyPayment(t.Context(), nil, signedNotification(t, refund)); err == nil {
		t.Fatal("refund accepted as payment")
	}
	if _, err = c.VerifyRefund(t.Context(), nil, signedNotification(t, pay)); err == nil {
		t.Fatal("payment accepted as refund")
	}
	c.config.Sanrun.SandboxMode = true
	v, err = c.VerifyPayment(t.Context(), nil, signedNotification(t, pay))
	if err != nil || !v.Sandbox {
		t.Fatalf("explicit sandbox app not labeled: %+v %v", v, err)
	}
}
func TestSanrunNotificationRejectsTampering(t *testing.T) {
	for _, scenario := range []string{"signature", "unknown-field", "appid", "merchant", "amount-fraction", "amount-overflow", "amount-zero", "missing-id", "missing-number", "future-state", "numeric-json", "null-json", "duplicate-key", "trailing-junk", "sandbox"} {
		t.Run(scenario, func(t *testing.T) {
			c := callbackClient(t)
			f := notificationFields("pay")
			switch scenario {
			case "appid":
				f["appId"] = "other"
			case "merchant":
				f["mchNo"] = "other"
			case "amount-fraction":
				f["amount"] = "12.34"
			case "amount-overflow":
				f["amount"] = "9223372036854775808"
			case "amount-zero":
				f["amount"] = "0"
			case "missing-id":
				f["orderId"] = ""
			case "missing-number":
				f["mchOrderNo"] = ""
			case "future-state":
				f["state"] = "mystery"
			case "sandbox":
				f["ifCode"] = "sandbox"
			}
			body := signedNotification(t, f)
			switch scenario {
			case "signature":
				body = []byte(strings.Replace(string(body), `"sign":"`, `"sign":"f`, 1))
			case "unknown-field":
				body = []byte(strings.Replace(string(body), "spaces and", "changed and", 1))
			case "numeric-json":
				body = []byte(strings.Replace(string(body), `"amount":"1234"`, `"amount":1234`, 1))
			case "null-json":
				body = []byte(strings.Replace(string(body), `"errCode":""`, `"errCode":null`, 1))
			case "duplicate-key":
				body = []byte(strings.TrimSuffix(string(body), "}") + `,"amount":"1234"}`)
			case "trailing-junk":
				body = append(body, []byte("garbage")...)
			}
			if _, err := c.VerifyPayment(t.Context(), nil, body); err == nil {
				t.Fatal("unverified notification accepted")
			}
		})
	}
}
func TestSanrunRefundQueriesValidateFacts(t *testing.T) {
	for _, scenario := range []string{"app", "merchant", "number", "payment-id", "refund-id", "amount-fraction", "state", "sandbox"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				row := refundWire("REF0001", "success")
				switch scenario {
				case "app":
					row["appId"] = "other"
				case "merchant":
					row["mchNo"] = "other"
				case "number":
					row["mchRefundNo"] = "other"
				case "payment-id":
					row["payOrderId"] = ""
				case "refund-id":
					row["orderId"] = ""
				case "amount-fraction":
					row["refundAmount"] = 1.2
				case "state":
					row["state"] = "mystery"
				case "sandbox":
					row["ifCode"] = "sandbox"
				}
				writeJSON(t, w, map[string]any{"refund": row})
			})
			if _, err := c.QueryRefund(t.Context(), "REF0001"); err == nil {
				t.Fatal("unverified refund fact accepted")
			}
		})
	}
}
