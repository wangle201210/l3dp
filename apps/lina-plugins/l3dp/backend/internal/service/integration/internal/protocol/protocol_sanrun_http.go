// This file signs the exact Sanrun request URI/body and reuses gateway app tokens through host-owned cache/locks.
// Primary contract: https://apipay.sanrun.fun/docs (merchant guide, checked 2026-12-02).
package protocol

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// sanrunAppToken is the provider-issued application token type, distinct from host user sessions.
const sanrunAppToken = "app"

const sanrunTokenNamespace = "sanrun-token"

// sanrunConfigured requires both gateway authentication layers and the configured business owner.
func (s *Client) sanrunConfigured() bool {
	c := s.config.Sanrun
	for _, value := range []string{c.AppKey, c.AppSecret, c.AppID, c.MerchantNo, c.SignSecret} {
		if value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\t\x00") {
			return false
		}
	}
	return true
}

// sanrunMAC signs original bytes and returns the provider's lowercase hexadecimal HMAC.
func sanrunMAC(secret, message string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(message))
	return hex.EncodeToString(m.Sum(nil))
}

// tokenKey isolates endpoint/app/credential rotations without exposing credentials in host cache/lock names.
func (s *Client) tokenKey() string {
	c := s.config.Sanrun
	h := sha256.Sum256([]byte(strings.Join([]string{c.BaseURL, c.AppKey, c.AppID, c.AppSecret, c.SignSecret}, "\x00")))
	return hex.EncodeToString(h[:])
}

// cachedToken reads acceleration data only; malformed/expired entries behave as misses.
func (s *Client) cachedToken(ctx context.Context, key string) (string, error) {
	item, ok, err := s.cache.Get(ctx, sanrunTokenNamespace, key)
	if err != nil {
		return "", domain.Unavailable(err)
	}
	if !ok || item == nil {
		return "", nil
	}
	var v struct {
		Token     string
		ExpiresAt int64
	}
	if json.Unmarshal([]byte(item.Value), &v) != nil || v.ExpiresAt <= time.Now().Unix() {
		return "", nil
	}
	return v.Token, nil
}

// sanrunToken coalesces cross-instance refreshes. A rejected old token cannot evict a newer token installed by another request.
func (s *Client) sanrunToken(ctx context.Context, rejected string) (token string, err error) {
	if !s.sanrunConfigured() {
		return "", domain.Unavailable(nil)
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	key := s.tokenKey()
	// Keep 128 digest bits and leave room for the host's plugin/tenant prefix (60 bytes total for l3dp platform scope).
	name := "sanrun:" + key[:32]
	for {
		cached, e := s.cachedToken(ctx, key)
		if e != nil {
			return "", e
		}
		if cached != "" && cached != rejected {
			return cached, nil
		}
		ticket, e := s.lock.Acquire(ctx, lockcap.AcquireInput{Name: name, Lease: min(max(2*s.config.Timeout, lockcap.DefaultLease), lockcap.MaxLease)})
		if e != nil {
			return "", domain.Unavailable(e)
		}
		if ticket != nil && ticket.Acquired {
			defer func() {
				releaseContext, releaseCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
				defer releaseCancel()
				if e := s.lock.Release(releaseContext, lockcap.ReleaseInput{Name: name, Ticket: ticket.Ticket}); e != nil && err == nil {
					token = ""
					err = domain.Unavailable(e)
				}
			}()
			cached, e = s.cachedToken(ctx, key)
			if e != nil {
				return "", e
			}
			if cached != "" && cached != rejected {
				return cached, nil
			}
			body, e := json.Marshal(struct {
				AppKey    string `json:"appKey"`
				AppSecret string `json:"appSecret"`
			}{s.config.Sanrun.AppKey, s.config.Sanrun.AppSecret})
			if e != nil {
				return "", domain.Invalid()
			}
			headers := make(http.Header)
			headers.Set("Content-Type", "application/json")
			headers.Set("Accept", "application/json")
			data, _, status, e := s.remote(ctx, http.MethodPost, strings.TrimRight(s.config.Sanrun.BaseURL, "/")+"/oauth/token", bytes.NewReader(body), headers)
			if e != nil {
				return "", e
			}
			var reply struct {
				AccessToken string `json:"accessToken"`
				TokenType   string `json:"tokenType"`
				ExpiresIn   int64  `json:"expiresIn"`
			}
			if status != http.StatusOK || json.Unmarshal(data, &reply) != nil || reply.AccessToken == "" || len(reply.AccessToken) > 8192 || strings.ContainsAny(reply.AccessToken, "\r\n\t ") || reply.TokenType != sanrunAppToken || reply.ExpiresIn <= 0 || reply.ExpiresIn > 86400 {
				return "", domain.Unavailable(gerror.New("invalid Sanrun token response"))
			}
			ttl := time.Duration(reply.ExpiresIn) * time.Second
			ttl -= min(30*time.Second, ttl/10)
			value, e := json.Marshal(struct {
				Token     string
				ExpiresAt int64
			}{reply.AccessToken, time.Now().Add(ttl).Unix()})
			if e != nil {
				return "", domain.Unavailable(e)
			}
			if _, e = s.cache.Set(ctx, sanrunTokenNamespace, key, string(value), ttl); e != nil {
				return "", domain.Unavailable(e)
			}
			return reply.AccessToken, nil
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", domain.Unavailable(gerror.New("Sanrun token refresh timed out"))
		case <-timer.C:
		}
	}
}

// sanrunRequest performs at most one token-refresh retry on 401; every attempt uses a new nonce and signature.
// A verified 404 is the only absence fact; 409 close remains an error for the ledger owner to reconcile by query.
func (s *Client) sanrunRequest(ctx context.Context, method, path string, input any, output any, auth *paymentAuthorization) error {
	if !s.sanrunConfigured() {
		return domain.Unavailable(nil)
	}
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return domain.Invalid()
		}
	}
	var token string
	if auth != nil {
		if auth.client != s || auth.token == "" {
			return domain.Invalid()
		}
		token = auth.token
	} else {
		var err error
		token, err = s.sanrunToken(ctx, "")
		if err != nil {
			return err
		}
	}
	for attempt := range 2 {
		target := strings.TrimRight(s.config.Sanrun.BaseURL, "/") + path
		u, err := url.Parse(target)
		if err != nil {
			return domain.Invalid()
		}
		random, err := nonce()
		if err != nil {
			return err
		}
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		c := s.config.Sanrun
		headers := make(http.Header)
		headers.Set("Accept", "application/json")
		if input != nil {
			headers.Set("Content-Type", "application/json")
		}
		headers.Set("Authorization", "Bearer "+token)
		headers.Set("X-Pay-App-Id", c.AppID)
		headers.Set("X-Pay-Timestamp", timestamp)
		headers.Set("X-Pay-Nonce", random)
		headers.Set("X-Pay-Signature", sanrunMAC(c.SignSecret, strings.Join([]string{c.AppID, timestamp, random, method, u.RequestURI(), string(body)}, "\n")))
		data, _, status, err := s.remote(ctx, method, target, bytes.NewReader(body), headers)
		if err != nil {
			return err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			token, err = s.sanrunToken(ctx, token)
			if err != nil {
				return err
			}
			continue
		}
		if status == http.StatusNotFound {
			// Only canonical document errors from authenticated query endpoints are absence facts.
			// Messages were checked with read-only random-number lookups on 2026-12-04;
			// generic JSON/HTML route errors must never retire a payment or trigger a refund create.
			var missing struct {
				Error string `json:"error"`
			}
			if method == http.MethodGet && json.Unmarshal(data, &missing) == nil {
				if number, ok := strings.CutPrefix(path, "/api/pay/v1/orders/"); ok && cleanNumber(number, 64) && missing.Error == "订单不存在" {
					return domain.NotFound()
				}
				if number, ok := strings.CutPrefix(path, "/api/pay/v1/refunds/"); ok && cleanNumber(number, 64) && missing.Error == "退款单不存在" {
					return domain.NotFound()
				}
			}
			return domain.Unavailable(gerror.New("Sanrun absence response does not match its API contract"))
		}
		if status < 200 || status >= 300 {
			return domain.Unavailable(gerror.New("Sanrun rejected the API request"))
		}
		if output != nil && json.Unmarshal(data, output) != nil {
			return domain.Unavailable(gerror.New("invalid Sanrun API response"))
		}
		return nil
	}
	return domain.Unavailable(nil)
}
