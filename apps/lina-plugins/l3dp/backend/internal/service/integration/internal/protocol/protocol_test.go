// This file provides isolated host-capability test doubles; production code never owns a process-local token cache or mutex.
package protocol

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// testCache models a governed cache instance shared by test protocol clients.
type testCache struct {
	cachecap.Service
	mu     sync.Mutex
	values map[string]cachecap.CacheItem
}

func newTestCache() *testCache { return &testCache{values: make(map[string]cachecap.CacheItem)} }
func (c *testCache) Get(_ context.Context, ns, key string) (*cachecap.CacheItem, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[ns+key]
	if ok && v.ExpireAt != nil && v.ExpireAt.Before(time.Now()) {
		ok = false
	}
	return &v, ok, nil
}
func (c *testCache) Set(_ context.Context, ns, key, value string, ttl time.Duration) (*cachecap.CacheItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	expires := time.Now().Add(ttl)
	v := cachecap.CacheItem{Value: value, ExpireAt: &expires}
	c.values[ns+key] = v
	return &v, nil
}

// testLock models ownership and the host's 64-byte limit after this platform-only plugin's scope is added.
type testLock struct {
	lockcap.Service
	mu   sync.Mutex
	held map[string]bool
}

func (l *testLock) Acquire(_ context.Context, in lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	if len("plugin:l3dp:tenant=0:"+in.Name) > lockcap.MaxNameBytes {
		return nil, gerror.New("plugin-scoped lock exceeds host name limit")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[in.Name] {
		return &lockcap.AcquireOutput{}, nil
	}
	if l.held == nil {
		l.held = make(map[string]bool)
	}
	l.held[in.Name] = true
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "opaque-test-ticket"}, nil
}
func (l *testLock) Release(_ context.Context, in lockcap.ReleaseInput) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.held[in.Name] || in.Ticket != "opaque-test-ticket" {
		return gerror.New("lock release must match the acquired scope and ticket")
	}
	delete(l.held, in.Name)
	return nil
}

// providerFixture owns fresh deployment values and explicit per-test capabilities.
type providerFixture struct {
	t      *testing.T
	config Config
}

func newProviderFixture(t *testing.T) *providerFixture {
	t.Helper()
	return &providerFixture{t: t, config: Config{Wechat: WechatConfig{AppID: "wx-app", AppSecret: "identity-secret"}, Sanrun: SanrunConfig{AppKey: "key", AppSecret: "token-secret", AppID: "A-app", MerchantNo: "M-merchant", SignSecret: "sign-secret", PaymentNotifyURL: "https://example.invalid/payment", RefundNotifyURL: "https://example.invalid/refund", ReturnURL: "https://example.invalid/return"}, SF: SFConfig{PartnerID: "partner", Checkword: "checkword-保密", PayMethod: 1}}}
}
func (f *providerFixture) client(handler http.HandlerFunc) *Client {
	f.t.Helper()
	server := httptest.NewServer(handler)
	f.t.Cleanup(server.Close)
	config := f.config
	config.Sanrun.BaseURL = server.URL
	config.Wechat.IdentityBaseURL = server.URL
	config.SF.BaseURL = server.URL
	c, err := New(config, server.Client(), newTestCache(), &testLock{})
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}
