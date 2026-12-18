// This file exchanges official-account OAuth codes independently from the Sanrun payment channels.

package protocol

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
	"net/url"
	"strings"
)

// WechatOAuthIdentity implements official-account web authorization, never returning OAuth credentials.
// Primary reference: https://developers.weixin.qq.com/doc/service/guide/h5/auth.html
func (s *Client) WechatOAuthIdentity(ctx context.Context, code string) (Identity, error) {
	return s.wechatExchange(ctx, code, false)
}

// WechatProfile requires an explicit userinfo grant. The base scope used by payment stays separate.
func (s *Client) WechatProfile(ctx context.Context, code string) (Identity, error) {
	return s.wechatExchange(ctx, code, true)
}

// wechatExchange keeps both the OAuth secret and short-lived access token within the protocol.
func (s *Client) wechatExchange(ctx context.Context, code string, profile bool) (Identity, error) {
	c := s.config.Wechat
	if c.AppID == "" || c.AppSecret == "" {
		return Identity{}, domain.Unavailable(nil)
	}
	if !cleanNumber(code, 256) {
		return Identity{}, domain.Invalid()
	}
	query := url.Values{"appid": {c.AppID}, "secret": {c.AppSecret}, "code": {code}, "grant_type": {"authorization_code"}}
	data, _, status, err := s.remote(ctx, http.MethodGet, strings.TrimRight(c.IdentityBaseURL, "/")+"/sns/oauth2/access_token?"+query.Encode(), nil, make(http.Header))
	if err != nil {
		return Identity{}, err
	}
	if status != http.StatusOK {
		return Identity{}, domain.Unavailable(nil)
	}
	var reply struct {
		OpenID      string `json:"openid"`
		UnionID     string `json:"unionid"`
		AccessToken string `json:"access_token"`
		Scope       string `json:"scope"`
		Snapshot    int    `json:"is_snapshotuser"`
		ErrorCode   int    `json:"errcode"`
	}
	scope := "snsapi_base"
	if profile {
		scope = "snsapi_userinfo"
	}
	if err = json.Unmarshal(data, &reply); err != nil || reply.ErrorCode != 0 || reply.OpenID == "" || reply.AccessToken == "" || reply.Scope != scope || reply.Snapshot != 0 {
		return Identity{}, domain.Unavailable(nil)
	}
	identity := Identity{OpenID: reply.OpenID, UnionID: reply.UnionID}
	if !profile {
		return identity, nil
	}
	query = url.Values{"access_token": {reply.AccessToken}, "openid": {reply.OpenID}, "lang": {"zh_CN"}}
	data, _, status, err = s.remote(ctx, http.MethodGet, strings.TrimRight(c.IdentityBaseURL, "/")+"/sns/userinfo?"+query.Encode(), nil, make(http.Header))
	if err != nil {
		return Identity{}, err
	}
	var info struct {
		OpenID    string `json:"openid"`
		Nickname  string `json:"nickname"`
		Avatar    string `json:"headimgurl"`
		ErrorCode int    `json:"errcode"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &info) != nil || info.ErrorCode != 0 || info.OpenID != identity.OpenID {
		return Identity{}, domain.Unavailable(nil)
	}
	name := []rune(strings.TrimSpace(info.Nickname))
	identity.DisplayName = string(name[:min(len(name), 64)])
	if u, e := url.Parse(info.Avatar); e == nil && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") && (u.Host == "thirdwx.qlogo.cn" || u.Host == "wx.qlogo.cn") && len(info.Avatar) <= 500 {
		u.Scheme = "https"
		identity.AvatarURL = u.String()
	}
	return identity, nil
}
