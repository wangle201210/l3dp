// This file signs the H5 page used for the WeChat JS-SDK address chooser.
// Reference: https://developers.weixin.qq.com/doc/service/guide/h5/jssdk.html

package protocol

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"lina-plugin-l3dp/backend/internal/domain"
)

// WechatAddressSignature signs only a fragment-free page URL already authorized by the H5 service.
func (s *Client) WechatAddressSignature(ctx context.Context, pageURL string) (WechatAddressConfig, error) {
	if pageURL == "" || strings.Contains(pageURL, "#") {
		return WechatAddressConfig{}, domain.Invalid()
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	ticket, _, err := s.wechatCredential(ctx, wechatTicketNamespace, "")
	if err != nil {
		return WechatAddressConfig{}, err
	}
	random, err := nonce()
	if err != nil {
		return WechatAddressConfig{}, err
	}
	now := time.Now().Unix()
	return WechatAddressConfig{
		AppID:     s.config.Wechat.AppID,
		Timestamp: now * 1000,
		NonceStr:  random,
		Signature: wechatAddressDigest(ticket, random, now, pageURL),
	}, nil
}

// wechatAddressDigest follows the JS-SDK wire format, including its required SHA-1 and unescaped URL.
func wechatAddressDigest(ticket, random string, timestamp int64, pageURL string) string {
	input := "jsapi_ticket=" + ticket + "&noncestr=" + random + "&timestamp=" + strconv.FormatInt(timestamp, 10) + "&url=" + pageURL
	sum := sha1.Sum([]byte(input))
	return hex.EncodeToString(sum[:])
}

// fetchWechatTicket retries once only for an explicit rejection of the account access token.
func (s *Client) fetchWechatTicket(ctx context.Context, key string) (string, int, error) {
	var rejected string
	for {
		token, code, err := s.wechatToken(ctx, rejected)
		if err != nil {
			return "", code, err
		}
		target := strings.TrimRight(s.config.Wechat.IdentityBaseURL, "/") + "/cgi-bin/ticket/getticket?access_token=" + url.QueryEscape(token) + "&type=jsapi"
		raw, _, status, err := s.remote(ctx, http.MethodGet, target, nil, http.Header{})
		if err != nil || status != http.StatusOK || !utf8.Valid(raw) {
			return "", 0, domain.Unavailable(nil)
		}
		fields, err := flatJSONFields(string(raw))
		if err != nil {
			return "", 0, domain.Unavailable(nil)
		}
		switch fields["errcode"] {
		case json.Number("40001"), json.Number("40014"), json.Number("42001"):
			if rejected == "" {
				rejected = token
				continue
			}
		case json.Number("0"):
			ticket, _ := fields["ticket"].(string)
			ttl, _ := fields["expires_in"].(json.Number)
			seconds, err := ttl.Int64()
			if err == nil && seconds > 0 && seconds <= 7200 && fields["errmsg"] == "ok" && validWechatToken(ticket) {
				return s.storeWechatCredential(ctx, wechatTicketNamespace, key, ticket, int(seconds))
			}
		}
		return "", 0, domain.Unavailable(nil)
	}
}
