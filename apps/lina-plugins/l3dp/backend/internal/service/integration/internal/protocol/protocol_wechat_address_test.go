// These tests cover the published JS-SDK signature example and local ticket handling only.

package protocol

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
)

// TestWechatAddressDigest uses the exact example from the official JS-SDK signature guide.
func TestWechatAddressDigest(t *testing.T) {
	const ticket = "sM4AOVdWfPE4DxkXGEs8VMCPGGVi4C3VM0P37wVUCFvkVAy_90u5h9nbSlYy3-Sl-HhTdfl2fzFy1AOcHKP7qg"
	got := wechatAddressDigest(ticket, "Wm3WZYTPz0wzccnW", 1414587457, "http://mp.weixin.qq.com?params=value")
	if got != "0f9de62fce790f9a083d5c99e95740ceb90c27ed" {
		t.Fatal("digest differs from the WeChat JS-SDK example")
	}
}

// TestWechatAddressSignature exercises credential refresh, coalesced misses, expiry and disclosure boundaries.
func TestWechatAddressSignature(t *testing.T) {
	var tokens, tickets atomic.Int32
	c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			writeJSON(t, w, map[string]any{"access_token": "private&token" + strconv.Itoa(int(tokens.Add(1))), "expires_in": 7200})
		case "/cgi-bin/ticket/getticket":
			n := tickets.Add(1)
			if r.Method != http.MethodGet || r.URL.RawQuery != "access_token=private%26token"+strconv.Itoa(int(min(n, 2)))+"&type=jsapi" {
				t.Error("invalid ticket request")
			}
			if n == 1 {
				writeJSON(t, w, map[string]int{"errcode": 42001})
				return
			}
			writeJSON(t, w, map[string]any{"errcode": 0, "errmsg": "ok", "ticket": "private-ticket", "expires_in": 7200})
		default:
			t.Error("unexpected provider route")
		}
	})
	const page = "https://example.invalid/x/l3dp/h5?z=%2f%23&a=x+y"
	for _, invalid := range []string{"", page + "#/orders"} {
		if _, err := c.WechatAddressSignature(t.Context(), invalid); !bizerr.Is(err, domain.CodeInvalid) || tokens.Load() != 0 {
			t.Fatal("invalid URL reached provider")
		}
	}
	var results [2]WechatAddressConfig
	var wg sync.WaitGroup
	start := time.Now().Unix()
	for i := range results {
		wg.Go(func() {
			got, err := c.WechatAddressSignature(t.Context(), page)
			if err != nil {
				t.Error(err)
				return
			}
			results[i] = got
		})
	}
	wg.Wait()
	if tokens.Load() != 2 || tickets.Load() != 2 || results[0].NonceStr == results[1].NonceStr {
		t.Fatal("expected a single token refresh, a shared ticket and distinct nonces")
	}
	for _, got := range results {
		if got.AppID != "wx-app" || got.Timestamp%1000 != 0 || got.Timestamp/1000 < start || got.Timestamp/1000 > time.Now().Unix() || len(got.NonceStr) != 32 || got.Signature != wechatAddressDigest("private-ticket", got.NonceStr, got.Timestamp/1000, page) {
			t.Fatal("invalid public JS-SDK config")
		}
		raw, err := json.Marshal(got)
		var fields map[string]any
		if err != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 4 || fields["appId"] != got.AppID || fields["nonceStr"] != got.NonceStr || fields["signature"] != got.Signature || fields["timestamp"] != float64(got.Timestamp) {
			t.Fatal("unexpected JS-SDK wire fields")
		}
	}
	cache := c.cache.(*testCache)
	for key, item := range cache.values {
		if strings.HasPrefix(key, wechatTicketNamespace) {
			if item.ExpireAt == nil || time.Until(*item.ExpireAt) >= 2*time.Hour || strings.Contains(key, "private") || strings.Contains(key, "secret") {
				t.Fatal("unsafe ticket cache scope or expiry")
			}
			expired := time.Now().Add(-time.Minute)
			item.ExpireAt = &expired
			cache.values[key] = item
		}
	}
	if _, err := c.WechatAddressSignature(t.Context(), page); err != nil || tickets.Load() != 3 || tokens.Load() != 2 {
		t.Fatal("expired ticket did not refresh independently")
	}
}

// TestWechatAddressTicketErrors verifies exact numeric codes, bounded retries, failed-cache behavior and redaction.
func TestWechatAddressTicketErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		calls      int32
	}{
		{"rejected", `{"errcode":40014,"errmsg":"private&token"}`, 2},
		{"permission", `{"errcode":48001,"errmsg":"identity-secret"}`, 1},
		{"absent", `{"ticket":"private","errmsg":"ok","expires_in":7200}`, 1},
		{"duplicate", `{"errcode":0,"errcode":40001,"ticket":"private","errmsg":"ok","expires_in":7200}`, 1},
		{"string", `{"errcode":"0","ticket":"private","errmsg":"ok","expires_in":7200}`, 1},
		{"malformed", `{"errcode":0,"ticket":"private","errmsg":"ok","expires_in":7200} garbage`, 1},
		{"invalid", `{"errcode":0,"ticket":"private value","errmsg":"ok","expires_in":7200}`, 1},
		{"expired", `{"errcode":0,"ticket":"private","errmsg":"ok","expires_in":0}`, 1},
		{"excessive", `{"errcode":0,"ticket":"private","errmsg":"ok","expires_in":7201}`, 1},
		{"contradiction", `{"errcode":0,"ticket":"private","errmsg":"failure","expires_in":7200}`, 1},
		{"cache", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
				if tc.name == "cache" {
					t.Error("cache failure reached provider")
				}
				if r.URL.Path == "/cgi-bin/stable_token" {
					writeJSON(t, w, map[string]any{"access_token": "private&token", "expires_in": 7200})
					return
				}
				calls.Add(1)
				if _, err := io.WriteString(w, tc.body); err != nil {
					t.Error(err)
				}
			})
			if tc.name == "cache" {
				c.cache = brokenWechatCache{}
			}
			got, err := c.WechatAddressSignature(t.Context(), "https://example.invalid/x/l3dp/h5")
			if got != (WechatAddressConfig{}) || calls.Load() != tc.calls || !bizerr.Is(err, domain.CodeUnavailable) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "secret") {
				t.Fatal("unexpected signature, retry count or provider error exposure")
			}
		})
	}
}
