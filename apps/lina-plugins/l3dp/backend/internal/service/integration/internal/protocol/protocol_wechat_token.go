// This file coalesces official-account stable token and JS-SDK ticket requests across plugin instances using the host cache and lock.
// Reference: https://developers.weixin.qq.com/doc/service/api/base/api_getstableaccesstoken.html

package protocol

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"lina-core/pkg/plugin/capability/lockcap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Separate global application credentials from end-user OAuth grants and payment-provider tokens.
const (
	wechatTokenNamespace  = "wechat-stable-token"
	wechatTicketNamespace = "wechat-jsapi-ticket"
)

// validWechatToken applies the same constraints on cache reads and provider responses.
func validWechatToken(value string) bool {
	return value != "" && len(value) <= 8192 && utf8.ValidString(value) && !strings.ContainsAny(value, " \t\n\r\x00")
}

// wechatToken never force-refreshes an app-wide credential. Rotation changes both cache and lock scopes.
func (s *Client) wechatToken(ctx context.Context, rejected string) (string, int, error) {
	return s.wechatCredential(ctx, wechatTokenNamespace, rejected)
}

// wechatCredential scopes both the shared cache and lease per credential type.
// Fetching a JS-SDK ticket may itself require a stable token, never the reverse.
func (s *Client) wechatCredential(ctx context.Context, namespace, rejected string) (token string, code int, err error) {
	c := s.config.Wechat
	if strings.TrimSpace(c.AppID) == "" || strings.TrimSpace(c.AppSecret) == "" {
		return "", 0, domain.Unavailable(nil)
	}
	var (
		digest = sha256.Sum256([]byte(strings.Join([]string{c.IdentityBaseURL, c.AppID, c.AppSecret}, "\x00")))
		key    = hex.EncodeToString(digest[:])
		name   = "wechat:" + key[:32]
		held   bool
	)
	if namespace == wechatTicketNamespace {
		name = "wx-ticket:" + key[:32]
	}
	for {
		item, found, e := s.cache.Get(ctx, namespace, key)
		if e != nil {
			return "", 0, domain.Unavailable(nil)
		}
		if found && item != nil && validWechatToken(item.Value) && item.Value != rejected && (item.ExpireAt == nil || item.ExpireAt.After(time.Now())) {
			return item.Value, 0, nil
		}
		if held {
			if namespace == wechatTicketNamespace {
				return s.fetchWechatTicket(ctx, key)
			}
			return s.fetchWechatToken(ctx, key)
		}
		ticket, e := s.lock.Acquire(ctx, lockcap.AcquireInput{Name: name, Lease: min(max(2*s.config.Timeout, lockcap.DefaultLease), lockcap.MaxLease)})
		if e != nil {
			return "", 0, domain.Unavailable(nil)
		}
		if ticket != nil && ticket.Acquired {
			// Recheck the shared cache after acquiring: another node may have replaced the rejected token.
			held = true
			defer func() {
				release, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
				defer stop()
				if e := s.lock.Release(release, lockcap.ReleaseInput{Name: name, Ticket: ticket.Ticket}); e != nil && err == nil {
					token, err = "", domain.Unavailable(nil)
				}
			}()
			continue
		}
		select {
		case <-ctx.Done():
			return "", 0, domain.Unavailable(nil)
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// fetchWechatToken stores only a validated token, with a lifetime shorter than the provider's remaining TTL.
func (s *Client) fetchWechatToken(ctx context.Context, key string) (string, int, error) {
	c := s.config.Wechat
	body, err := json.Marshal(struct {
		Grant  string `json:"grant_type"`
		App    string `json:"appid"`
		Secret string `json:"secret"`
		Force  bool   `json:"force_refresh"`
	}{"client_credential", c.AppID, c.AppSecret, false})
	if err != nil {
		return "", 0, domain.Invalid()
	}
	raw, _, status, err := s.remote(ctx, http.MethodPost, strings.TrimRight(c.IdentityBaseURL, "/")+"/cgi-bin/stable_token", bytes.NewReader(body), http.Header{"Content-Type": {"application/json"}})
	if err != nil {
		return "", 0, err
	}
	var reply struct {
		Code    int    `json:"errcode"`
		Token   string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	if status != http.StatusOK || !utf8.Valid(raw) || json.Unmarshal(raw, &reply) != nil {
		return "", 0, domain.Unavailable(nil)
	}
	if reply.Code != 0 || reply.Seconds <= 0 || reply.Seconds > 7200 || !validWechatToken(reply.Token) {
		return "", reply.Code, domain.Unavailable(nil)
	}
	return s.storeWechatCredential(ctx, wechatTokenNamespace, key, reply.Token, reply.Seconds)
}

// storeWechatCredential reserves a safety window before the provider's credential expiry.
func (s *Client) storeWechatCredential(ctx context.Context, namespace, key, value string, seconds int) (string, int, error) {
	ttl := time.Duration(seconds) * time.Second
	ttl -= min(5*time.Minute, ttl/10)
	if _, err := s.cache.Set(ctx, namespace, key, value, ttl); err != nil {
		return "", 0, domain.Unavailable(nil)
	}
	return value, 0, nil
}
