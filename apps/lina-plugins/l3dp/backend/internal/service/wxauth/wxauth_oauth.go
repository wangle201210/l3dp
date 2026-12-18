// This file binds official WeChat OAuth state to an HttpOnly browser cookie.
// Primary reference: https://developers.weixin.qq.com/doc/service/guide/h5/auth.html
package wxauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type browserState struct {
	Owner    int    `json:"o,omitempty"`
	Ticket   string `json:"t,omitempty"`
	Nonce    string `json:"n"`
	ShopCode string `json:"s"`
	Expires  int64  `json:"e"`
}

// signature uses a protocol-specific domain separator, never a host session signing key.
func (s *serviceImpl) signature(payload string) ([]byte, error) {
	mac := hmac.New(sha256.New, []byte(s.config.AppSecret))
	if _, err := mac.Write([]byte("l3dp-web-oauth-state-v1\n" + payload)); err != nil {
		return nil, domain.Unavailable(err)
	}
	return mac.Sum(nil), nil
}

// Authorize requests the optional profile only for a pending identity in the same browser.
func (s *serviceImpl) Authorize(ctx context.Context, shopCode, profileTicket string) (Authorization, error) {
	if profileTicket != "" {
		if _, err := s.pending(ctx, profileTicket); err != nil {
			return Authorization{}, err
		}
	}
	return s.authorize(ctx, shopCode, profileTicket, 0)
}

// authorize signs the authorization purpose as well as the browser nonce.
func (s *serviceImpl) authorize(ctx context.Context, shopCode, profileTicket string, owner int) (Authorization, error) {
	site, err := h5url.Site(s.config.SiteURL)
	if err != nil || s.config.AppID == "" || s.config.AppSecret == "" {
		return Authorization{}, domain.Unavailable(nil)
	}
	if shopCode != "" && !h5url.ValidShopCode(shopCode) {
		return Authorization{}, domain.Invalid()
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return Authorization{}, domain.Unavailable(err)
	}
	scope := "snsapi_base"
	if profileTicket != "" {
		scope = "snsapi_userinfo"
	}
	state := browserState{Owner: owner, Ticket: profileTicket, Nonce: hex.EncodeToString(random[:]), ShopCode: shopCode, Expires: s.now().Add(10 * time.Minute).Unix()}
	data, err := json.Marshal(state)
	if err != nil {
		return Authorization{}, domain.Unavailable(err)
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	signature, err := s.signature(payload)
	if err != nil {
		return Authorization{}, err
	}
	cookie := s.ClearCookie(ctx)
	cookie.Value = payload + "." + base64.RawURLEncoding.EncodeToString(signature)
	cookie.MaxAge = 600
	cookie.Expires = time.Unix(state.Expires, 0)
	callback := *site
	callback.Path = cookiePath + "/callback"
	auth := url.URL{Scheme: "https", Host: "open.weixin.qq.com", Path: "/connect/oauth2/authorize", Fragment: "wechat_redirect"}
	auth.RawQuery = url.Values{"appid": {s.config.AppID}, "redirect_uri": {callback.String()}, "response_type": {"code"}, "scope": {scope}, "state": {state.Nonce}}.Encode()
	return Authorization{URL: auth.String(), Cookie: cookie}, nil
}

// Callback rejects a copied/expired/malformed state before any provider or account call.
func (s *serviceImpl) Callback(ctx context.Context, code, state, cookie string) (CallbackResult, error) {
	if s.config.AppSecret == "" {
		return CallbackResult{}, domain.Unavailable(nil)
	}
	if len(cookie) > 2048 || len(state) != 32 || len(code) > 256 {
		return CallbackResult{}, domain.Denied()
	}
	payload, signature, ok := strings.Cut(cookie, ".")
	if !ok {
		return CallbackResult{}, domain.Denied()
	}
	expected, err := s.signature(payload)
	if err != nil {
		return CallbackResult{}, err
	}
	actual, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(actual, expected) {
		return CallbackResult{}, domain.Denied()
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return CallbackResult{}, domain.Denied()
	}
	var saved browserState
	if json.Unmarshal(data, &saved) != nil || saved.Expires <= s.now().Unix() || saved.Expires > s.now().Add(10*time.Minute).Unix() || !hmac.Equal([]byte(saved.Nonce), []byte(state)) || (saved.ShopCode != "" && !h5url.ValidShopCode(saved.ShopCode)) {
		return CallbackResult{}, domain.Denied()
	}
	if _, err = h5url.Client(saved.ShopCode, ""); err != nil {
		return CallbackResult{}, err
	}
	if saved.Ticket != "" {
		return s.addProfile(ctx, saved, code)
	}
	if strings.TrimSpace(code) == "" || code == "authdeny" {
		return CallbackResult{}, domain.Denied()
	}
	return s.startLogin(ctx, code, saved.ShopCode)
}

// ClearCookie uses the configured origin to support loopback development without trusting request headers.
func (s *serviceImpl) ClearCookie(_ context.Context) *http.Cookie {
	secure := true
	if site, err := h5url.Site(s.config.SiteURL); err == nil {
		secure = site.Scheme == "https"
	}
	return &http.Cookie{Name: StateCookieName, Path: cookiePath, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0)}
}

// FailureURL returns the stable same-origin H5 path without provider messages or account identifiers.
func (s *serviceImpl) FailureURL(_ context.Context, cause error) (string, error) {
	destination, err := h5url.Client("", "")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(destination)
	if err != nil {
		return "", domain.Unavailable(nil)
	}
	code := "wechat_login_failed"
	if bizerr.Is(cause, domain.CodeUnavailable) {
		code = "wechat_unavailable"
	}
	q := u.Query()
	q.Set("authError", code)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
