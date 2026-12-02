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
	if err = json.Unmarshal(data, &reply); err != nil || reply.ErrorCode != 0 || reply.OpenID == "" || reply.AccessToken == "" || reply.Scope != "snsapi_base" || reply.Snapshot != 0 {
		return Identity{}, domain.Unavailable(nil)
	}
	return Identity{OpenID: reply.OpenID, UnionID: reply.UnionID}, nil
}
