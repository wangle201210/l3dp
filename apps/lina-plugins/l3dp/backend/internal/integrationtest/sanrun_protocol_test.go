// This file connects the production Sanrun token/HMAC HTTP client to the real PostgreSQL payment/refund lifecycle.
// Its loopback gateway uses only test credentials and already-documented wire fields; no external network or real funds are involved.

package integrationtest

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
)

// gatewayTokenCache is an explicitly constructed owner-capability fixture, never a production cache implementation.
type gatewayTokenCache struct {
	cachecap.Service
	mu    sync.Mutex
	items map[string]cachecap.CacheItem
}

func (c *gatewayTokenCache) Get(_ context.Context, namespace, key string) (*cachecap.CacheItem, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[namespace+":"+key]
	return &item, ok, nil
}
func (c *gatewayTokenCache) Set(_ context.Context, namespace, key, value string, ttl time.Duration) (*cachecap.CacheItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expires := time.Now().Add(ttl)
	item := cachecap.CacheItem{Key: key, Value: value, ExpireAt: &expires}
	c.items[namespace+":"+key] = item
	return &item, nil
}

// gatewayTokenLock validates owner ticket reuse for the single-test token refresh.
type gatewayTokenLock struct{ lockcap.Service }

func (gatewayTokenLock) Acquire(context.Context, lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "fixture-ticket"}, nil
}
func (gatewayTokenLock) Release(_ context.Context, in lockcap.ReleaseInput) error {
	if in.Ticket != "fixture-ticket" {
		return domain.Conflict()
	}
	return nil
}

// gatewayMAC reproduces only the public wire signature in an independent HTTP peer.
func gatewayMAC(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// gatewayNotification signs every nonempty original string, including an extra field that must not be silently dropped.
func gatewayNotification(t *testing.T, fields map[string]string) []byte {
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
	fields["sign"] = gatewayMAC("fixture-sign-secret", strings.Join(parts, "&"))
	body, err := json.Marshal(fields)
	requireNoError(t, err)
	return body
}

// TestSanrunPreflightRejectsWithoutReservation exercises local configuration and app authentication
// before any gateway order can exist. Existing attempts remain subject to provider verification.
func TestSanrunPreflightRejectsWithoutReservation(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		var tokenCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/oauth/token" {
				t.Errorf("unexpected order request %s", r.URL.Path)
			}
			tokenCalls.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(server.Close)
		input := payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"}
		live, err := f.orders.Place(f.ctx, f.selection("preflight-live"))
		requireNoError(t, err)
		existing, err := f.payments.Create(f.ctx, live.ID, input)
		requireNoError(t, err)
		for _, scenario := range []string{"credentials", "callback", "refund-missing", "refund-insecure", "return", "token"} {
			c := integration.SanrunConfig{BaseURL: server.URL, AppKey: "fixture", AppSecret: "fixture", AppID: "app", MerchantNo: "shop", SignSecret: "key", PaymentNotifyURL: server.URL, RefundNotifyURL: server.URL}
			switch scenario {
			case "credentials":
				c.AppKey = "   "
			case "callback":
				c.PaymentNotifyURL = ""
			case "refund-missing":
				c.RefundNotifyURL = ""
			case "refund-insecure":
				c.RefundNotifyURL = "http://invalid.example/refund"
			case "return":
				c.ReturnURL = "http://invalid.example"
			}
			remote, err := integration.New(integration.Config{Sanrun: c}, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
			requireNoError(t, err)
			svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
			requireNoError(t, err)
			order, err := f.orders.Place(f.ctx, f.selection("preflight-"+scenario))
			requireNoError(t, err)
			_, err = svc.Create(f.ctx, order.ID, input)
			requireCode(t, err, domain.CodeUnavailable)
			assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: order.ID}), 0)
			requireNoError(t, svc.Close(f.ctx, order.ID))
			requireNoError(t, f.orders.CancelUnpaid(f.ctx, order.ID, ordering.Customer))
			if scenario == "credentials" {
				_, err = svc.Create(f.ctx, live.ID, input)
				requireCode(t, err, domain.CodeUnavailable)
				requireCode(t, svc.Close(f.ctx, live.ID), domain.CodeUnavailable)
				assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: existing.ID, Status: domain.Waiting, PaymentNo: existing.Number}), 1)
				requireCode(t, f.orders.CancelUnpaid(f.ctx, live.ID, ordering.Customer), domain.CodeConflict)
			}
		}
		if tokenCalls.Load() != 1 {
			t.Fatalf("local configuration should stop before token exchange, requests=%d", tokenCalls.Load())
		}
	})
}

// singleReadTokenCache simulates the shared cache going offline just after preflight.
type singleReadTokenCache struct {
	cachecap.Service
	reads int
}

func (c *singleReadTokenCache) Get(context.Context, string, string) (*cachecap.CacheItem, bool, error) {
	c.reads++
	if c.reads > 1 {
		return nil, false, domain.Unavailable(nil)
	}
	return &cachecap.CacheItem{Value: `{"Token":"fixture-token","ExpiresAt":` + strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10) + `}`}, true, nil
}

// TestSanrunPreflightSurvivesCacheOutage requires one authenticated POST with
// the prepared credential and a persisted acknowledgement on the claimed number.
func TestSanrunPreflightSurvivesCacheOutage(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			var in struct {
				Number string `json:"mchOrderNo"`
				Amount int64  `json:"amount"`
			}
			if r.Method != http.MethodPost || r.URL.Path != "/api/pay/v1/orders" || r.Header.Get("Authorization") != "Bearer fixture-token" ||
				json.NewDecoder(r.Body).Decode(&in) != nil || in.Number == "" || in.Amount != 2700 {
				t.Error("unexpected gateway request after payment preflight")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if err := json.NewEncoder(w).Encode(map[string]any{
				"order":      map[string]any{"payOrderId": "fixture-id", "mchOrderNo": in.Number, "appId": "app", "mchNo": "shop", "state": "paying", "amount": in.Amount},
				"credential": map[string]string{"codeUrl": "weixin://wxpay/bizpayurl?pr=fixture"},
			}); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)
		cache := &singleReadTokenCache{}
		cfg := integration.SanrunConfig{BaseURL: server.URL, AppKey: "fixture", AppSecret: "fixture", AppID: "app", MerchantNo: "shop", SignSecret: "key", PaymentNotifyURL: server.URL, RefundNotifyURL: server.URL}
		remote, err := integration.New(integration.Config{Sanrun: cfg}, server.Client(), cache, gatewayTokenLock{})
		requireNoError(t, err)
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		o, err := f.orders.Place(f.ctx, f.selection("preflight-cache-outage"))
		requireNoError(t, err)
		p, err := svc.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		if err != nil || cache.reads != 1 || requests.Load() != 1 || p.CodeURL == "" {
			t.Fatalf("preflight reads=%d gateway calls=%d err=%v", cache.reads, requests.Load(), err)
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{Id: p.ID, OrderId: o.ID, PaymentNo: p.Number, Status: domain.Waiting, PrepayReference: "fixture-id"}), 1)
	})
}

// TestSanrunHTTPToPostgresLifecycle proves real wire signatures, cached tokens, verified callbacks, exact amounts and full refund persistence together.
func TestSanrunHTTPToPostgresLifecycle(t *testing.T) {
	for _, channel := range []integration.PaymentChannel{integration.ChannelWXNative, integration.ChannelJSAPI} {
		t.Run(string(channel), func(t *testing.T) { testSanrunLifecycle(t, channel) })
	}
}

func testSanrunLifecycle(t *testing.T, channel integration.PaymentChannel) {
	jsapi := channel == integration.ChannelJSAPI
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		var (
			mu                                               sync.Mutex
			tokenCalls, createCalls, queryCalls, refundCalls int
			merchantNumber, refundNumber                     string
			paid                                             bool
			nonces                                           = make(map[string]bool)
		)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read gateway request: %v", err)
				w.WriteHeader(400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			write := func(v any) {
				if err := json.NewEncoder(w).Encode(v); err != nil {
					t.Errorf("encode test gateway: %v", err)
				}
			}
			if r.URL.Path == "/sns/oauth2/access_token" && jsapi {
				if r.URL.Query().Get("code") != "one-use" {
					write(map[string]any{"errcode": 40029})
					return
				}
				write(map[string]any{"openid": "verified-payer", "access_token": "private", "scope": "snsapi_base"})
				return
			}
			if r.URL.Path == "/oauth/token" {
				var credentials struct {
					AppKey    string `json:"appKey"`
					AppSecret string `json:"appSecret"`
				}
				if json.Unmarshal(body, &credentials) != nil || credentials.AppKey != "fixture-key" || credentials.AppSecret != "fixture-secret" {
					t.Error("wrong token credentials")
					w.WriteHeader(401)
					return
				}
				tokenCalls++
				write(map[string]any{"accessToken": "fixture-token", "tokenType": "app", "expiresIn": 3600})
				return
			}
			ts, nonce := r.Header.Get("X-Pay-Timestamp"), r.Header.Get("X-Pay-Nonce")
			signed := strings.Join([]string{"fixture-app", ts, nonce, r.Method, r.URL.RequestURI(), string(body)}, "\n")
			seconds, err := strconv.ParseInt(ts, 10, 64)
			if err != nil || time.Since(time.Unix(seconds, 0)) > time.Minute || nonce == "" || nonces[nonce] || r.Header.Get("Authorization") != "Bearer fixture-token" || r.Header.Get("X-Pay-App-Id") != "fixture-app" || !hmac.Equal([]byte(r.Header.Get("X-Pay-Signature")), []byte(gatewayMAC("fixture-sign-secret", signed))) {
				t.Error("real client did not authenticate exact method/URI/body with a fresh nonce")
				w.WriteHeader(401)
				return
			}
			nonces[nonce] = true
			order := func() map[string]any {
				state := "paying"
				if paid {
					state = "success"
				}
				return map[string]any{"payOrderId": "gateway-" + merchantNumber, "mchOrderNo": merchantNumber, "appId": "fixture-app", "mchNo": "fixture-merchant", "state": state, "amount": 2700}
			}
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/api/pay/v1/orders":
				var in struct {
					Number   string            `json:"mchOrderNo"`
					Amount   int64             `json:"amount"`
					Way      string            `json:"wayCode"`
					Extra    map[string]string `json:"channelExtra"`
					ClientIP string            `json:"clientIp"`
				}
				if json.Unmarshal(body, &in) != nil || in.Amount != 2700 || (!jsapi && (in.Way != "WX_NATIVE" || in.Extra != nil)) || (jsapi && (in.Way != "WX_JSAPI" || len(in.Extra) != 1 || in.Extra["sub_openid"] != "verified-payer")) || in.ClientIP != "203.0.113.8" {
					t.Error("wire creation lost server-owned amount, channel or address")
					w.WriteHeader(400)
					return
				}
				if merchantNumber != "" && merchantNumber != in.Number {
					t.Error("creation retry allocated a different merchant number")
				}
				merchantNumber = in.Number
				createCalls++
				credential := map[string]string{"codeUrl": "weixin://wxpay/bizpayurl?pr=fixture"}
				if jsapi {
					credential = map[string]string{"appId": "wx-account", "timeStamp": "1795996800", "nonceStr": "nonce", "package": "prepay_id=wx-id", "prepayId": "wx-id", "paySign": "YWJjZA==", "signType": "RSA"}
				}
				write(map[string]any{"order": order(), "credential": credential, "idempotent": createCalls > 1})
			case r.Method == http.MethodGet && r.URL.Path == "/api/pay/v1/orders/"+merchantNumber:
				queryCalls++
				write(map[string]any{"order": order()})
			case r.Method == http.MethodPost && r.URL.Path == "/api/pay/v1/refunds":
				var in struct {
					Number  string `json:"mchRefundNo"`
					Payment string `json:"mchOrderNo"`
					Amount  int64  `json:"refundAmount"`
				}
				if json.Unmarshal(body, &in) != nil || in.Payment != merchantNumber || in.Amount != 2700 {
					t.Error("wire refund was not the full original payment")
					w.WriteHeader(400)
					return
				}
				refundNumber = in.Number
				refundCalls++
				write(map[string]any{"refund": map[string]any{"orderId": "gateway-" + refundNumber, "mchRefundNo": refundNumber, "payOrderId": "gateway-" + merchantNumber, "appId": "fixture-app", "mchNo": "fixture-merchant", "state": "processing", "refundAmount": 2700}})
			default:
				t.Errorf("unexpected production protocol request %s %s", r.Method, r.URL.RequestURI())
				w.WriteHeader(404)
			}
		}))
		defer server.Close()
		cfg := integration.Config{Sanrun: integration.SanrunConfig{BaseURL: server.URL, AppKey: "fixture-key", AppSecret: "fixture-secret", AppID: "fixture-app", MerchantNo: "fixture-merchant", SignSecret: "fixture-sign-secret", PaymentNotifyURL: "https://print.example.invalid/x/l3dp/api/v1/callbacks/sanrun", RefundNotifyURL: "https://print.example.invalid/x/l3dp/api/v1/callbacks/sanrun"}}
		if jsapi {
			cfg.Wechat = integration.WechatConfig{AppID: "wx-account", AppSecret: "test-only", IdentityBaseURL: server.URL}
			cfg.SanrunJSAPI = cfg.Sanrun
			cfg.SanrunJSAPI.Enabled = true
			cfg.Sanrun.AppID = "other-app"
			cfg.Sanrun.SignSecret = "other-secret"
		}
		remote, err := integration.New(cfg, server.Client(), &gatewayTokenCache{items: make(map[string]cachecap.CacheItem)}, gatewayTokenLock{})
		requireNoError(t, err)
		svc, err := payservice.New(f.actor, remote, orderactivity.New(), payservice.Config{})
		requireNoError(t, err)
		o, err := f.orders.Place(f.ctx, f.selection("real-sanrun-http"))
		requireNoError(t, err)
		input := payservice.CreateInput{Channel: channel, ClientIP: "203.0.113.8"}
		if jsapi {
			_, err = svc.Create(f.ctx, o.ID, input)
			requireCode(t, err, domain.CodeInvalid)
			input.WechatCode = "invalid"
			_, err = svc.Create(f.ctx, o.ID, input)
			requireCode(t, err, domain.CodeUnavailable)
			assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}), 0)
			input.WechatCode = "one-use"
		}
		p, err := svc.Create(f.ctx, o.ID, input)
		requireNoError(t, err)
		again, err := svc.Create(f.ctx, o.ID, input)
		requireNoError(t, err)
		if p.Number != again.Number || (!jsapi && p.CodeURL == "") || (jsapi && (p.JSAPI == nil || again.JSAPI == nil || p.JSAPI.AppID != "wx-account" || p.CodeURL != "")) || p.Status != string(domain.Waiting) {
			t.Fatalf("real gateway creation did not converge: %+v %+v", p, again)
		}
		if jsapi {
			wrong := integration.PaymentResult{Number: p.Number, AmountFen: 2700, TransactionID: "gateway-" + p.Number, State: "success", PaidAt: time.Now()}
			requireCode(t, svc.ApplyPayment(f.ctx, wrong), domain.CodeConflict)
		}
		mu.Lock()
		paid = true
		mu.Unlock()
		verified, err := svc.Get(f.ctx, p.Number)
		requireNoError(t, err)
		if verified.JSAPI != nil || verified.Status != string(domain.Success) || verified.AmountFen != 2700 || f.order(t, o.ID).Status != string(domain.PendingReview) {
			t.Fatal("verified HTTP query did not persist payment")
		}
		payBody := gatewayNotification(t, map[string]string{"orderType": "pay", "orderId": "gateway-" + p.Number, "mchNo": "fixture-merchant", "mchOrderNo": p.Number, "appId": "fixture-app", "state": "success", "amount": "2700", "notifyUrl": "https://print.example.invalid/x/l3dp/api/v1/callbacks/sanrun", "extra": "signed-extra"})
		payResult, err := remote.VerifyPayment(f.ctx, make(http.Header), payBody)
		requireNoError(t, err)
		requireNoError(t, svc.ApplyPayment(f.ctx, payResult))
		if after, err := svc.Get(f.ctx, p.Number); err != nil || after.PaidAt != verified.PaidAt {
			t.Fatal("callback replay replaced first local verification time", err)
		}
		requireNoError(t, f.orders.RequestRefund(f.ctx, o.ID, "original full refund"))
		r := f.refundRow(t, o.ID)
		isolateRecoveryQueues(t, f, o.ID, 0)
		past := time.Now().UTC().Add(-time.Minute)
		_, err = dao.Refund.Ctx(f.ctx).Where(do.Refund{Id: r.Id}).Data(do.Refund{NextActionAt: &past}).Update()
		requireNoError(t, err)
		requireNoError(t, svc.ProcessRefunds(f.ctx, 10))
		if f.refundRow(t, o.ID).Status != string(domain.Processing) {
			t.Fatal("real gateway refund request did not persist processing")
		}
		refundBody := gatewayNotification(t, map[string]string{"orderType": "refund", "orderId": "gateway-" + r.RefundNo, "mchOrderNo": r.RefundNo, "payOrderId": "gateway-" + p.Number, "appId": "fixture-app", "mchNo": "fixture-merchant", "state": "success", "amount": "2700"})
		refundResult, err := remote.VerifyRefund(f.ctx, make(http.Header), refundBody)
		requireNoError(t, err)
		if refundResult.PaymentNumber != "" || refundResult.PaymentID != "gateway-"+p.Number {
			t.Fatal("notification correlation invented an absent merchant payment number")
		}
		requireNoError(t, svc.ApplyRefund(f.ctx, refundResult))
		requireNoError(t, svc.ApplyRefund(f.ctx, refundResult))
		if f.order(t, o.ID).Status != string(domain.Refunded) {
			t.Fatal("verified gateway refund notification did not finish the commercial refund")
		}
		mu.Lock()
		defer mu.Unlock()
		if tokenCalls != 1 || createCalls != 2 || queryCalls != 1 || refundCalls != 1 {
			t.Fatalf("wire flow or token reuse wrong: token=%d create=%d query=%d refund=%d", tokenCalls, createCalls, queryCalls, refundCalls)
		}
		assertRows(t, dao.Payment.Ctx(f.ctx).Where(do.Payment{OrderId: o.ID}), 1)
		assertRows(t, dao.OrderEvent.Ctx(f.ctx).Where(do.OrderEvent{OrderId: o.ID, EventType: domain.EventRefunded}), 1)
	})
}
