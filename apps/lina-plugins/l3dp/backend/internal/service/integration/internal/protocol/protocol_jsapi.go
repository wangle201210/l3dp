// This file validates Sanrun JSAPI configuration and signed WeChat invocation fields.

package protocol

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// JSAPICredential preserves the signed WeChat types verbatim, including the decimal timestamp string.
type JSAPICredential struct {
	AppID     string `json:"appId" dc:"付款公众号标识" eg:"wx1234567890123456"`
	TimeStamp string `json:"timeStamp" dc:"微信签名原文中的秒数字符串，不可转换" eg:"1795996800"`
	NonceStr  string `json:"nonceStr" dc:"本次微信签名随机串" eg:"8efab519"`
	Package   string `json:"package" dc:"微信预支付标识原文" eg:"prepay_id=wx123456"`
	SignType  string `json:"signType" dc:"微信签名类型，固定为RSA" eg:"RSA"`
	PaySign   string `json:"paySign" dc:"三润生成的微信支付签名" eg:"YWJjZA=="`
}

// jsapiExtra deliberately binds the payer to the merchant's own sub_appid.
type jsapiExtra struct {
	SubOpenID string `json:"sub_openid"`
}

// JSAPIAppID does not depend on an OAuth login session. A missing configuration hides only the new entry.
func (s *Client) JSAPIAppID() string {
	if !s.config.Sanrun.JSAPIEnabled || !s.paymentConfigured() || s.config.Wechat.AppSecret == "" {
		return ""
	}
	return s.config.Wechat.AppID
}

// valid rejects missing, mixed or malformed launch credentials before the customer sees them.
func (v JSAPICredential) valid(appID, prepayID string) bool {
	ts, err := strconv.ParseInt(v.TimeStamp, 10, 64)
	if err != nil || ts <= 0 || strconv.FormatInt(ts, 10) != v.TimeStamp {
		return false
	}
	if appID == "" || v.AppID != appID || !cleanNumber(v.NonceStr, 32) || !cleanNumber(prepayID, 128) ||
		strings.ContainsAny(v.NonceStr+prepayID, " ") || v.Package != "prepay_id="+prepayID || v.SignType != "RSA" || v.PaySign == "" || len(v.PaySign) > 1024 {
		return false
	}
	_, err = base64.StdEncoding.DecodeString(v.PaySign)
	return err == nil
}
