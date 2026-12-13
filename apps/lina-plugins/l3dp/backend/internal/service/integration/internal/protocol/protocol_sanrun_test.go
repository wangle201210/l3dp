// This file exercises actual Sanrun HTTP bytes, two authentication layers, state/ownership validation and shared token refresh without real keys or providers.
package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
)

// TestSanrunMissingDocumentRequiresStructuredError distinguishes documented absence from proxy errors and outages.
func TestSanrunMissingDocumentRequiresStructuredError(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		status int
		body   string
		absent bool
	}{
		{"document-absent", http.StatusNotFound, `{"error":"订单不存在"}`, true},
		{"generic-json-404", http.StatusNotFound, `{"error":"Not Found"}`, false},
		{"wrong-document", http.StatusNotFound, `{"error":"退款单不存在"}`, false},
		{"empty-404", http.StatusNotFound, "", false},
		{"html-404", http.StatusNotFound, "<html>Not found</html>", false},
		{"unrelated-json", http.StatusNotFound, `{"message":"not found"}`, false},
		{"empty-error", http.StatusNotFound, `{"error":" "}`, false},
		{"wrong-error-type", http.StatusNotFound, `{"error":404}`, false},
		{"upstream-outage", http.StatusServiceUnavailable, `{"error":"payment order not found"}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				verifySanrunRequest(t, r)
				if r.Method != http.MethodGet || r.URL.Path != "/api/pay/v1/orders/PAY0001" {
					t.Error("absence query changed method or scoped merchant number")
				}
				w.WriteHeader(scenario.status)
				if _, err := io.WriteString(w, scenario.body); err != nil {
					t.Error(err)
				}
			})
			_, err := c.QueryPayment(t.Context(), "PAY0001")
			if scenario.absent {
				if !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatalf("scoped document absence lost its classification: %v", err)
				}
			} else if !bizerr.Is(err, domain.CodeUnavailable) {
				t.Fatalf("untrusted response became a document absence fact: %v", err)
			}
		})
	}
}

// writeJSON keeps fake responses independent of the production wire decoder.
func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

// orderWire is the documented gateway identity/amount projection, never a local order record.
func orderWire(number, state string) map[string]any {
	return map[string]any{"payOrderId": "P-gateway", "mchOrderNo": number, "appId": "A-app", "mchNo": "M-merchant", "state": state, "amount": int64(1234)}
}

// refundWire retains the gateway payment identity independently of mchRefundNo.
func refundWire(number, state string) map[string]any {
	return map[string]any{"orderId": "R-gateway", "mchRefundNo": number, "payOrderId": "P-gateway", "appId": "A-app", "mchNo": "M-merchant", "state": state, "refundAmount": int64(1234)}
}

// verifySanrunRequest independently signs exactly the request URI/body received by the HTTP server.
func verifySanrunRequest(t *testing.T, r *http.Request) []byte {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Error(err)
	}
	msg := strings.Join([]string{r.Header.Get("X-Pay-App-Id"), r.Header.Get("X-Pay-Timestamp"), r.Header.Get("X-Pay-Nonce"), r.Method, r.URL.RequestURI(), string(body)}, "\n")
	mac := hmac.New(sha256.New, []byte("sign-secret"))
	mac.Write([]byte(msg))
	if r.Header.Get("X-Pay-App-Id") != "A-app" || r.Header.Get("X-Pay-Nonce") == "" || !hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(r.Header.Get("X-Pay-Signature"))) {
		t.Error("request signature did not match received wire bytes")
	}
	return body
}

func TestSanrunPaymentProtocol(t *testing.T) {
	for _, channel := range []PaymentChannel{ChannelWXNative, ChannelAliWap} {
		t.Run(string(channel), func(t *testing.T) {
			var tokens, creates int
			nonces := map[string]bool{}
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					tokens++
					var v map[string]string
					if json.NewDecoder(r.Body).Decode(&v) != nil || v["appKey"] != "key" || v["appSecret"] != "token-secret" {
						t.Error("bad token credentials")
					}
					writeJSON(t, w, map[string]any{"accessToken": "token-" + string(rune('0'+tokens)), "tokenType": "app", "expiresIn": 3600})
					return
				}
				body := verifySanrunRequest(t, r)
				n := r.Header.Get("X-Pay-Nonce")
				if nonces[n] {
					t.Error("request retry reused nonce")
				}
				nonces[n] = true
				if r.Header.Get("Authorization") == "Bearer token-1" {
					w.WriteHeader(401)
					return
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/api/pay/v1/orders":
					creates++
					var v map[string]any
					if json.Unmarshal(body, &v) != nil || v["mchOrderNo"] != "PAY0001" || v["amount"] != float64(1234) || v["notifyUrl"] != "https://example.invalid/payment" {
						t.Error("incorrect original create request")
					}
					way := "WX_NATIVE"
					credential := map[string]any{"codeUrl": "weixin://wxpay/bizpayurl?pr=opaque"}
					if channel == ChannelAliWap {
						way = "ALI_WAP"
						credential = map[string]any{"payUrl": "https://openapi.alipay.com/gateway.do?biz_content=opaque"}
					}
					if v["wayCode"] != way {
						t.Error("wrong channel")
					}
					writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "paying"), "credential": credential})
				case strings.HasSuffix(r.URL.Path, "/close"):
					writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "closed")})
				default:
					if r.URL.RequestURI() != "/api/pay/v1/orders/PAY0001" {
						t.Error("query lost merchant number")
					}
					writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "success")})
				}
			})
			request, err := client.PreparePayment(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			request.Number, request.Channel, request.AmountFen, request.Description = "PAY0001", channel, 1234, "模型打印"
			created, err := client.CreatePayment(t.Context(), request)
			if err != nil || created.Result == nil || created.Result.State != "waiting" || created.PrepayID != "P-gateway" || created.Sandbox {
				t.Fatalf("create %+v %v", created, err)
			}
			if channel == ChannelWXNative && created.CodeURL == "" || channel == ChannelAliWap && created.PayURL == "" {
				t.Fatal("missing browser credential")
			}
			before := time.Now().UTC()
			paid, err := client.QueryPayment(t.Context(), "PAY0001")
			if err != nil || paid.State != "success" || paid.TransactionID != "P-gateway" || paid.AmountFen != 1234 || paid.PaidAt.Before(before) {
				t.Fatalf("query %+v %v", paid, err)
			}
			if err := client.ClosePayment(t.Context(), "PAY0001"); err != nil {
				t.Fatal(err)
			}
			if tokens != 2 || creates != 1 {
				t.Fatalf("token cache/retry counts token=%d creates=%d", tokens, creates)
			}
		})
	}
}

func TestSanrunPaymentValidation(t *testing.T) {
	for _, scenario := range []string{"wrong-app", "wrong-merchant", "wrong-number", "wrong-amount", "fractional-amount", "overflow-amount", "missing-id", "unknown-state", "unsafe-qr", "unsafe-payurl", "pending-success", "sandbox-denied"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				verifySanrunRequest(t, r)
				order := orderWire("PAY0001", "paying")
				credential := map[string]any{"codeUrl": "weixin://wxpay/bizpayurl?pr=opaque", "payUrl": "https://mapi.alipay.com/gateway.do?valid=1"}
				switch scenario {
				case "wrong-app":
					order["appId"] = "other"
				case "wrong-merchant":
					order["mchNo"] = "other"
				case "wrong-number":
					order["mchOrderNo"] = "other"
				case "wrong-amount":
					order["amount"] = 1233
				case "fractional-amount":
					order["amount"] = 12.34
				case "overflow-amount":
					order["amount"] = json.Number("9223372036854775808")
				case "missing-id":
					order["payOrderId"] = ""
				case "unknown-state":
					order["state"] = "unrecognized"
				case "unsafe-qr":
					credential["codeUrl"] = "weixin://evil/bizpayurl?pr=x"
				case "unsafe-payurl":
					credential["payUrl"] = "https://openapi.alipay.com.evil.test/gateway.do"
				case "pending-success":
					order["state"] = "success"
				case "sandbox-denied":
					credential["sandbox"] = "true"
				}
				writeJSON(t, w, map[string]any{"order": order, "credential": credential, "pending": scenario == "pending-success"})
			})
			channel := ChannelWXNative
			if scenario == "unsafe-payurl" {
				channel = ChannelAliWap
			}
			if _, err := client.CreatePayment(t.Context(), PaymentRequest{Number: "PAY0001", Channel: channel, AmountFen: 1234, Description: "打印"}); err == nil {
				t.Fatal("invalid gateway response accepted")
			}
		})
	}
}

// TestSanrunIdempotentPaymentWithoutCredential reproduces the live gateway's order-only repeat response.
func TestSanrunIdempotentPaymentWithoutCredential(t *testing.T) {
	for _, channel := range []PaymentChannel{ChannelWXNative, ChannelAliWap} {
		t.Run(string(channel), func(t *testing.T) {
			for _, scenario := range []string{"original", "missing-first", "wrong-app", "wrong-amount", "invalid-credential"} {
				t.Run(scenario, func(t *testing.T) {
					f := newProviderFixture(t)
					client := f.client(func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/oauth/token" {
							writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
							return
						}
						verifySanrunRequest(t, r)
						order := orderWire("PAY0001", "paying")
						reply := map[string]any{"order": order, "idempotent": scenario != "missing-first"}
						switch scenario {
						case "wrong-app":
							order["appId"] = "another-app"
						case "wrong-amount":
							order["amount"] = 1233
						case "invalid-credential":
							reply["credential"] = map[string]any{"codeUrl": "https://invalid.example", "payUrl": "https://invalid.example"}
						}
						writeJSON(t, w, reply)
					})
					got, err := client.CreatePayment(t.Context(), PaymentRequest{Number: "PAY0001", Channel: channel, AmountFen: 1234, Description: "打印"})
					if scenario != "original" {
						if err == nil {
							t.Fatal("invalid response accepted as a recoverable original order")
						}
						return
					}
					if err != nil || got.Result == nil || got.Result.State != "waiting" || got.Result.Number != "PAY0001" || got.Result.AmountFen != 1234 || got.PrepayID != "P-gateway" || got.CodeURL != "" || got.PayURL != "" {
						t.Fatalf("original payment facts lost: %+v, %v", got, err)
					}
				})
			}
		})
	}
}

// TestSanrunQueryCredential checks production responses even when the order has no ifCode.
// A missing refund callback must block creation without preventing existing order lookups.
func TestSanrunQueryCredential(t *testing.T) {
	for _, flag := range []string{"true", "invalid", "false", ""} {
		t.Run("sandbox="+flag, func(t *testing.T) {
			f := newProviderFixture(t)
			f.config.Sanrun.RefundNotifyURL = ""
			client := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				verifySanrunRequest(t, r)
				state := "success"
				if r.Method == http.MethodPost {
					state = "closed"
				}
				writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", state), "credential": map[string]string{"sandbox": flag}})
			})
			result, err := client.QueryPayment(t.Context(), "PAY0001")
			closeErr := client.ClosePayment(t.Context(), "PAY0001")
			if flag == "true" || flag == "invalid" {
				if err == nil || closeErr == nil || result.State == "success" {
					t.Fatal("production accepted a sandbox or invalid credential")
				}
			} else if err != nil || closeErr != nil || result.State != "success" || result.Sandbox {
				t.Fatalf("existing order verification failed: %+v %v %v", result, err, closeErr)
			}
		})
	}
}

func TestSanrunStatesAndSandboxMode(t *testing.T) {
	for _, tc := range []struct {
		remote, want string
		pending      bool
	}{{"created", "created", false}, {"created", "unknown", true}, {"paying", "waiting", false}, {"paying", "unknown", true}, {"success", "success", false}, {"failed", "failed", false}, {"closed", "closed", false}} {
		t.Run(tc.remote+tc.want, func(t *testing.T) {
			f := newProviderFixture(t)
			f.config.Sanrun.SandboxMode = true
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", tc.remote), "pending": tc.pending})
			})
			v, err := c.QueryPayment(t.Context(), "PAY0001")
			if err != nil || v.State != tc.want || !v.Sandbox {
				t.Fatalf("state %+v %v", v, err)
			}
		})
	}
}

func TestSanrunRefundProtocol(t *testing.T) {
	f := newProviderFixture(t)
	c := f.client(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
			return
		}
		body := verifySanrunRequest(t, r)
		state := "success"
		if r.Method == http.MethodPost {
			state = "processing"
			var v map[string]any
			if json.Unmarshal(body, &v) != nil || v["mchRefundNo"] != "REF0001" || v["mchOrderNo"] != "PAY0001" || v["refundAmount"] != float64(1234) {
				t.Error("wrong refund request")
			}
		}
		writeJSON(t, w, map[string]any{"refund": refundWire("REF0001", state)})
	})
	v, err := c.Refund(t.Context(), RefundRequest{Number: "REF0001", PaymentNumber: "PAY0001", AmountFen: 1234, Reason: "审核前全额退款"})
	if err != nil || v.State != "processing" || v.PaymentNumber != "PAY0001" || v.PaymentID != "P-gateway" {
		t.Fatalf("refund %+v %v", v, err)
	}
	v, err = c.QueryRefund(t.Context(), "REF0001")
	if err != nil || v.State != "success" || v.RefundID != "R-gateway" || v.PaymentID != "P-gateway" || v.PaymentNumber != "" || v.AmountFen != 1234 || v.RefundedAt.IsZero() {
		t.Fatalf("query refund %+v %v", v, err)
	}
}

func TestSanrun401BoundAndExactGETURI(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(map[bool]string{true: "401-twice", false: "exact-uri"}[reject], func(t *testing.T) {
			f := newProviderFixture(t)
			var calls, tokens int
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					tokens++
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				calls++
				verifySanrunRequest(t, r)
				if r.URL.RequestURI() != "/api/pay/v1/orders/PAY0001?first=a%2Bb&next=2" {
					t.Error("signature URI lost exact query")
				}
				if reject {
					w.WriteHeader(401)
					return
				}
				writeJSON(t, w, map[string]any{"ok": true})
			})
			err := c.sanrunRequest(t.Context(), http.MethodGet, "/api/pay/v1/orders/PAY0001?first=a%2Bb&next=2", nil, nil, nil)
			if reject && (err == nil || calls != 2 || tokens != 2) {
				t.Fatalf("unbounded401: %v calls=%d tokens=%d", err, calls, tokens)
			}
			if !reject && (err != nil || calls != 1 || tokens != 1) {
				t.Fatalf("GET failed %v", err)
			}
		})
	}
}

// TestSanrunTokenExpiredCacheRefresh checks cold/hit/expired refreshes against the same scoped host lock contract.
func TestSanrunTokenExpiredCacheRefresh(t *testing.T) {
	var tokens atomic.Int64
	c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			t.Errorf("unexpected request path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(t, w, map[string]any{"accessToken": "token-" + strconv.FormatInt(tokens.Add(1), 10), "tokenType": "app", "expiresIn": 3600})
	})
	first, err := c.sanrunToken(t.Context(), "")
	if err != nil || first != "token-1" {
		t.Fatalf("cold token refresh failed: %v", err)
	}
	cached, err := c.sanrunToken(t.Context(), "")
	if err != nil || cached != first || tokens.Load() != 1 {
		t.Fatalf("valid token was not reused: calls=%d err=%v", tokens.Load(), err)
	}
	cache := c.cache.(*testCache)
	cache.mu.Lock()
	key := sanrunTokenNamespace + c.tokenKey()
	item := cache.values[key]
	expired := time.Now().Add(-time.Second)
	item.ExpireAt = &expired
	cache.values[key] = item
	cache.mu.Unlock()
	refreshed, err := c.sanrunToken(t.Context(), "")
	if err != nil || refreshed != "token-2" || tokens.Load() != 2 {
		t.Fatalf("expired token refresh failed: calls=%d err=%v", tokens.Load(), err)
	}
}

func TestSanrunTokenSharedConcurrency(t *testing.T) {
	var tokens atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			tokens.Add(1)
			writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
			return
		}
		writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "paying")})
	}))
	defer server.Close()
	f := newProviderFixture(t)
	f.config.Sanrun.BaseURL = server.URL
	cache, lock := newTestCache(), &testLock{}
	c1, err := New(f.config, server.Client(), cache, lock)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := New(f.config, server.Client(), cache, lock)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			c := c1
			if i%2 == 1 {
				c = c2
			}
			if _, e := c.QueryPayment(t.Context(), "PAY0001"); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if tokens.Load() != 1 {
		t.Fatalf("shared host cache failed: tokens=%d", tokens.Load())
	}
}

// TestSanrunDocumentedSandboxCredential uses the guide's exact string-valued sandbox flag, never a guessed JSON boolean.
func TestSanrunDocumentedSandboxCredential(t *testing.T) {
	f := newProviderFixture(t)
	f.config.Sanrun.SandboxMode = true
	c := f.client(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
			return
		}
		writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "paying"), "credential": map[string]string{"sandbox": "true", "codeUrl": "sandbox://pay/P-gateway"}})
	})
	v, err := c.CreatePayment(t.Context(), PaymentRequest{Number: "PAY0001", Channel: ChannelWXNative, AmountFen: 1234, Description: "独立测试应用"})
	if err != nil || !v.Sandbox || v.Result == nil || !v.Result.Sandbox || v.CodeURL != "" || v.PayURL != "" {
		t.Fatalf("documented sandbox credential rejected: %+v %v", v, err)
	}
}

func TestSanrunClosePreservesInactiveFacts(t *testing.T) {
	for _, tc := range []struct {
		state    string
		status   int
		accepted bool
	}{{"closed", 200, true}, {"failed", 200, true}, {"success", 200, false}, {"success", 409, false}, {"paying", 200, false}} {
		t.Run(tc.state+http.StatusText(tc.status), func(t *testing.T) {
			f := newProviderFixture(t)
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				w.WriteHeader(tc.status)
				writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", tc.state)})
			})
			err := c.ClosePayment(t.Context(), "PAY0001")
			if (err == nil) != tc.accepted {
				t.Fatalf("close state=%s status=%d accepted=%v err=%v", tc.state, tc.status, tc.accepted, err)
			}
		})
	}
}

func TestSanrunTransportAndInputLimits(t *testing.T) {
	for _, scenario := range []string{"http-error", "malformed", "oversize", "redirect", "404", "invalid-token", "numeric-token-expiry"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderFixture(t)
			calls := 0
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path == "/oauth/token" {
					if scenario == "invalid-token" {
						writeJSON(t, w, map[string]any{"accessToken": "bad token", "tokenType": "app", "expiresIn": 3600})
						return
					}
					if scenario == "numeric-token-expiry" {
						writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 1.5})
						return
					}
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				switch scenario {
				case "http-error":
					w.WriteHeader(503)
				case "malformed":
					if _, e := io.WriteString(w, "broken"); e != nil {
						t.Error(e)
					}
				case "oversize":
					if _, e := io.WriteString(w, strings.Repeat("x", 2*1024*1024+1)); e != nil {
						t.Error(e)
					}
				case "redirect":
					http.Redirect(w, r, "/not-followed", 302)
				case "404":
					w.WriteHeader(404)
				}
			})
			if _, err := c.QueryPayment(t.Context(), "PAY0001"); err == nil {
				t.Fatal("invalid response accepted")
			}
			if calls > 2 {
				t.Fatal("unexpected transport retry or redirect")
			}
		})
	}
	if _, err := New(Config{}, nil, nil, &testLock{}); err == nil {
		t.Fatal("nil host cache accepted")
	}
	if _, err := New(Config{}, nil, newTestCache(), nil); err == nil {
		t.Fatal("nil host lock accepted")
	}
}

func TestSanrunLongRefundReasonAndCreatedWithoutCredential(t *testing.T) {
	f := newProviderFixture(t)
	c := f.client(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
			return
		}
		if r.URL.Path == "/api/pay/v1/orders" {
			writeJSON(t, w, map[string]any{"order": orderWire("PAY0001", "created")})
			return
		}
		var v map[string]any
		if json.NewDecoder(r.Body).Decode(&v) != nil || len(v["reason"].(string)) != 1000 {
			t.Error("local accepted refund reason was lost")
		}
		writeJSON(t, w, map[string]any{"refund": refundWire("REF0001", "processing")})
	})
	v, err := c.CreatePayment(t.Context(), PaymentRequest{Number: "PAY0001", Channel: ChannelWXNative, AmountFen: 1234, Description: "打印"})
	if err != nil || v.Result == nil || v.Result.State != "created" || v.CodeURL != "" || v.PayURL != "" {
		t.Fatalf("created without credential: %+v %v", v, err)
	}
	if _, err = c.Refund(t.Context(), RefundRequest{Number: "REF0001", PaymentNumber: "PAY0001", AmountFen: 1234, Reason: strings.Repeat("r", 1000)}); err != nil {
		t.Fatal(err)
	}
}

// TestSanrunRefundReasonUnicodeBoundaries proves accepted customer text reaches the
// gateway without exceeding the existing byte envelope or splitting UTF-8 bytes.
func TestSanrunRefundReasonUnicodeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason string
		wire   string
	}{
		{name: "empty"},
		{name: "short-chinese", reason: "审核前全额退款", wire: "审核前全额退款"},
		{name: "ascii-limit", reason: strings.Repeat("r", 1000), wire: strings.Repeat("r", 1000)},
		{name: "chinese-character-limit", reason: strings.Repeat("退", 1000), wire: strings.Repeat("退", 333)},
		{name: "emoji-character-limit", reason: strings.Repeat("😀", 1000), wire: strings.Repeat("😀", 250)},
		{name: "mixed-exact-byte-limit", reason: strings.Repeat("r", 997) + "退", wire: strings.Repeat("r", 997) + "退"},
		{name: "mixed-multibyte-boundary", reason: strings.Repeat("r", 998) + "退", wire: strings.Repeat("r", 998)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			f := newProviderFixture(t)
			c := f.client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					writeJSON(t, w, map[string]any{"accessToken": "token", "tokenType": "app", "expiresIn": 3600})
					return
				}
				calls++
				var body struct {
					Number        string `json:"mchRefundNo"`
					PaymentNumber string `json:"mchOrderNo"`
					Amount        int64  `json:"refundAmount"`
					Reason        string `json:"reason"`
				}
				if err := json.Unmarshal(verifySanrunRequest(t, r), &body); err != nil {
					t.Error(err)
				}
				if r.Method != http.MethodPost || r.URL.Path != "/api/pay/v1/refunds" || body.Number != "REF0001" || body.PaymentNumber != "PAY0001" || body.Amount != 1234 {
					t.Error("refund financial identity or amount changed")
				}
				if body.Reason != tc.wire || len(body.Reason) > 1000 || !utf8.ValidString(body.Reason) {
					t.Errorf("unexpected wire reason: bytes=%d validUTF8=%v", len(body.Reason), utf8.ValidString(body.Reason))
				}
				writeJSON(t, w, map[string]any{"refund": refundWire("REF0001", "success")})
			})
			in := RefundRequest{Number: "REF0001", PaymentNumber: "PAY0001", AmountFen: 1234, Reason: tc.reason}
			out, err := c.Refund(t.Context(), in)
			if err != nil || out.State != "success" || out.RefundID != "R-gateway" || out.PaymentID != "P-gateway" || out.PaymentNumber != "PAY0001" || out.AmountFen != 1234 || out.RefundedAt.IsZero() || calls != 1 {
				t.Fatalf("accepted reason did not reach gateway: %+v %v calls=%d", out, err, calls)
			}
			if in.Reason != tc.reason {
				t.Fatal("the caller's complete refund reason changed")
			}
		})
	}
	for _, reason := range []string{strings.Repeat("r", 1001), strings.Repeat("退", 1001), string([]byte{0xff})} {
		t.Run("invalid-reason", func(t *testing.T) {
			var calls int
			f := newProviderFixture(t)
			c := f.client(func(w http.ResponseWriter, r *http.Request) { calls++ })
			if _, err := c.Refund(t.Context(), RefundRequest{Number: "REF0001", PaymentNumber: "PAY0001", AmountFen: 1234, Reason: reason}); err == nil || calls != 0 {
				t.Fatalf("invalid reason accepted or sent to gateway: %v calls=%d", err, calls)
			}
		})
	}
}
