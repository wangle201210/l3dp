// These tests use only a local HTTP server and fresh host capability fakes. No live credentials or followers are involved.

package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"lina-core/pkg/plugin/capability/cachecap"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
)

// employeeTemplate builds one isolated, stable notification request.
func employeeTemplate() WechatTemplateMessage {
	return WechatTemplateMessage{OpenID: "employee", TemplateID: "template", ClientMessageID: "claim_23", Data: map[string]string{"thing1": "打印", "number2": "42"}}
}

// TestWechatTemplateWire covers list, filtering and a first-token rejection using the same client ID on retry.
func TestWechatTemplateWire(t *testing.T) {
	var tokens, sends atomic.Int32
	c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			var got map[string]any
			if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, map[string]any{"grant_type": "client_credential", "appid": "wx-app", "secret": "identity-secret", "force_refresh": false}) {
				t.Error("unexpected application token request")
			}
			writeJSON(t, w, map[string]any{"access_token": "private&token" + strconv.Itoa(int(tokens.Add(1))), "expires_in": 7200})
		case "/cgi-bin/template/get_all_private_template":
			if r.Method != http.MethodGet || r.URL.Query().Get("access_token") != "private&token1" {
				t.Error("unexpected template list request")
			}
			writeJSON(t, w, map[string]any{"template_list": []map[string]string{
				{"template_id": "subscription", "title": "订阅模板消息", "content": "{{content.DATA}}"},
				{"template_id": "template", "title": "订单通知", "content": "类型 {{thing1.DATA}}", "example": "sensitive example"},
			}})
		case "/cgi-bin/message/template/send":
			n := sends.Add(1)
			var got map[string]any
			expected := map[string]any{"touser": "employee", "template_id": "template", "client_msg_id": "claim_23", "data": map[string]any{"thing1": map[string]any{"value": "打印"}, "number2": map[string]any{"value": "42"}}}
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, expected) {
				t.Error("invalid template payload or unexpected extra fields")
			}
			if n == 1 {
				if r.URL.Query().Get("access_token") != "private&token1" {
					t.Error("missed shared token")
				}
				writeJSON(t, w, map[string]int{"errcode": 42001})
				return
			}
			if r.URL.Query().Get("access_token") != "private&token2" {
				t.Error("rejected token retained")
			}
			writeJSON(t, w, map[string]any{"errcode": 0, "errmsg": "ok", "msgid": 200228332})
		default:
			t.Error("unexpected route")
		}
	})
	list, err := c.WechatTemplates(t.Context())
	if err != nil || !reflect.DeepEqual(list, []WechatTemplate{{ID: "template", Title: "订单通知", Content: "类型 {{thing1.DATA}}"}}) {
		t.Fatal("list response did not project the sole business template", err)
	}
	if code, err := c.SendWechatTemplate(t.Context(), employeeTemplate()); code != 0 || err != nil || tokens.Load() != 2 || sends.Load() != 2 {
		t.Fatalf("template refresh failed: code=%d err=%v tokens=%d sends=%d", code, err, tokens.Load(), sends.Load())
	}
}

// TestWechatTemplateAcceptance rejects incomplete, ambiguous or negative responses and never leaks provider diagnostics.
func TestWechatTemplateAcceptance(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		code       int
		calls      int32
	}{
		{"absent", `{"msgid":1}`, 0, 1},
		{"null", `{"errcode":null,"msgid":1}`, 0, 1},
		{"ambiguous", `{"errcode":0,"msgid":1,"errcode":40001}`, 0, 1},
		{"missing-id", `{"errcode":0}`, 0, 1},
		{"string-id", `{"errcode":0,"msgid":"1"}`, 0, 1},
		{"bad-id", `{"errcode":0,"msgid":0}`, 0, 1},
		{"contradiction", `{"errcode":0,"errmsg":"fail","msgid":1}`, 0, 1},
		{"redirect", `{"errcode":0,"msgid":1}`, 0, 1},
		{"invalid-id", `{"errcode":40003,"errmsg":"employee private identity-secret"}`, 40003, 1},
		{"unauthorized", `{"errcode":48001}`, 48001, 1},
		{"expired", `{"errcode":40001}`, 40001, 2},
		{"obsolete", `{"errcode":40014}`, 40014, 2},
		{"quota", `{"errcode":45009}`, 45009, 1},
		{"malformed", `{"errcode":0,"msgid":1} garbage`, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cgi-bin/stable_token" {
					writeJSON(t, w, map[string]any{"access_token": "private", "expires_in": 350})
					return
				}
				calls.Add(1)
				if tc.name == "redirect" {
					w.Header().Set("Location", "/unexpected")
					w.WriteHeader(http.StatusTemporaryRedirect)
				}
				if _, err := io.WriteString(w, tc.body); err != nil {
					t.Error(err)
				}
			})
			code, err := c.SendWechatTemplate(t.Context(), employeeTemplate())
			if code != tc.code || !bizerr.Is(err, domain.CodeUnavailable) || calls.Load() != tc.calls {
				t.Fatalf("unexpected result: code=%d calls=%d err=%v", code, calls.Load(), err)
			}
			if strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "employee") || strings.Contains(err.Error(), "identity-secret") {
				t.Fatal("leaked provider diagnostic")
			}
		})
	}
}

// TestWechatTemplatesHandlesUnauthenticatedReplies distinguishes a real empty template list from failures.
func TestWechatTemplatesHandlesUnauthenticatedReplies(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		valid       bool
	}{
		{"none", `{"template_list":[]}`, true},
		{"subscription-only", `{"template_list":[{"title":"订阅模板消息","content":"{{content.DATA}}"}]}`, true},
		{"invalid", `{"template_list":[{}]}`, false},
		{"absent", `{}`, false},
		{"denied", `{"errcode":48001,"template_list":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cgi-bin/stable_token" {
					writeJSON(t, w, map[string]any{"access_token": "token", "expires_in": 3600})
					return
				}
				if _, err := io.WriteString(w, tc.reply); err != nil {
					t.Error(err)
				}
			})
			list, err := c.WechatTemplates(t.Context())
			if tc.valid != (err == nil) || len(list) != 0 || tc.valid && list == nil {
				t.Fatalf("wrong empty-list handling: %v %v", list, err)
			}
		})
	}
}

// TestWechatStableToken uses two startup clients backed by one host cache to exercise rotation and expiry.
func TestWechatStableToken(t *testing.T) {
	var tokens atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cgi-bin/stable_token" {
			tokens.Add(1)
			time.Sleep(10 * time.Millisecond)
			writeJSON(t, w, map[string]any{"access_token": "token", "expires_in": 7200})
			return
		}
		writeJSON(t, w, map[string]any{"template_list": []int{}})
	}))
	t.Cleanup(server.Close)
	var (
		cache  = newTestCache()
		locks  = &testLock{}
		config = newProviderFixture(t).config
	)
	config.Wechat.IdentityBaseURL = server.URL
	start := func() *Client {
		c, err := New(config, server.Client(), cache, locks)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	var wg sync.WaitGroup
	for _, c := range []*Client{start(), start()} {
		wg.Go(func() {
			if _, err := c.WechatTemplates(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if tokens.Load() != 1 {
		t.Fatal("concurrent cache miss was not coalesced")
	}
	for key, item := range cache.values {
		if !strings.HasPrefix(key, wechatTokenNamespace) || strings.Contains(key, "secret") || item.ExpireAt == nil || time.Until(*item.ExpireAt) >= 2*time.Hour {
			t.Fatal("token cache has unsafe scope or lifetime")
		}
		expired := time.Now().Add(-time.Minute)
		item.ExpireAt = &expired
		cache.values[key] = item
	}
	if _, err := start().WechatTemplates(t.Context()); err != nil || tokens.Load() != 2 {
		t.Fatal("expired token reused", err)
	}
	config.Wechat.AppSecret = "rotated"
	if _, err := start().WechatTemplates(t.Context()); err != nil || tokens.Load() != 3 {
		t.Fatal("different credentials reused a token", err)
	}
}

// TestWechatStableTokenFailure verifies invalid inputs never send and rejected credentials stay private.
func TestWechatStableTokenFailure(t *testing.T) {
	var requests atomic.Int32
	c := newProviderFixture(t).client(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/cgi-bin/stable_token" {
			t.Error("unexpected send with invalid token")
		}
		writeJSON(t, w, map[string]any{"errcode": 40164, "errmsg": "identity-secret private"})
	})
	in := employeeTemplate()
	in.ClientMessageID = ""
	if _, err := c.SendWechatTemplate(t.Context(), in); !bizerr.Is(err, domain.CodeInvalid) || requests.Load() != 0 {
		t.Fatal("message without stable ID reached provider")
	}
	code, err := c.SendWechatTemplate(t.Context(), employeeTemplate())
	if code != 40164 || !bizerr.Is(err, domain.CodeUnavailable) || strings.Contains(err.Error(), "identity-secret") || requests.Load() != 1 {
		t.Fatal("credential failure not propagated securely")
	}
	c.config.Wechat.AppSecret = ""
	if _, err = c.WechatTemplates(t.Context()); !bizerr.Is(err, domain.CodeUnavailable) || requests.Load() != 1 {
		t.Fatal("disabled account attempted remote I/O")
	}
}

// brokenWechatCache simulates a shared storage outage without changing global state.
type brokenWechatCache struct{ cachecap.Service }

func (brokenWechatCache) Get(context.Context, string, string) (*cachecap.CacheItem, bool, error) {
	return nil, false, errors.New("secret cache backend")
}

// TestWechatUnavailableCache verifies that cache failures never trigger unlocked requests or expose diagnostics.
func TestWechatUnavailableCache(t *testing.T) {
	c := newProviderFixture(t).client(func(http.ResponseWriter, *http.Request) { t.Error("unexpected unlocked access") })
	c.cache = brokenWechatCache{}
	if _, err := c.WechatTemplates(t.Context()); !bizerr.Is(err, domain.CodeUnavailable) || strings.Contains(err.Error(), "secret") {
		t.Fatal("unsafe cache failure")
	}
}
