// This file provides isolated host-capability test doubles; production code never owns a process-local token cache or mutex.
package protocol

import (
	"context"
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

// testLock models scoped lock ownership without a real backend.
type testLock struct {
	lockcap.Service
	mu   sync.Mutex
	held bool
}

func (l *testLock) Acquire(context.Context, lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held {
		return &lockcap.AcquireOutput{}, nil
	}
	l.held = true
	return &lockcap.AcquireOutput{Acquired: true, Ticket: "opaque-test-ticket"}, nil
}
func (l *testLock) Release(context.Context, lockcap.ReleaseInput) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held = false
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
