// This file obtains a stable provider access token per operation and requests a genuine official Mini Program code image.
// It has no local token cache, session minting, image fabrication or file-center metadata.

package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg" // Register the official binary JPEG response format for strict decoding.
	_ "image/png"  // Register the official binary PNG response format for strict decoding.
	"net/http"
	"net/url"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
)

// stableWechatToken uses force_refresh=false so independent operations do not invalidate each other's active provider tokens.
func (s *Client) stableWechatToken(ctx context.Context) (string, error) {
	c := s.config.Wechat
	if c.AppID == "" || c.AppSecret == "" {
		return "", domain.Unavailable(nil)
	}
	request := struct {
		GrantType string `json:"grant_type"`
		AppID     string `json:"appid"`
		Secret    string `json:"secret"`
		Force     bool   `json:"force_refresh"`
	}{"client_credential", c.AppID, c.AppSecret, false}
	body, err := json.Marshal(request)
	if err != nil {
		return "", domain.Invalid()
	}
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	data, _, status, err := s.remote(ctx, http.MethodPost, strings.TrimRight(c.IdentityBaseURL, "/")+"/cgi-bin/stable_token", bytes.NewReader(body), headers)
	if err != nil {
		return "", err
	}
	var reply struct {
		Token     string `json:"access_token"`
		ExpiresIn int    `json:"expires_in"`
		ErrorCode int    `json:"errcode"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &reply) != nil || reply.ErrorCode != 0 || reply.Token == "" || reply.ExpiresIn <= 0 {
		return "", domain.Unavailable(nil)
	}
	return reply.Token, nil
}

// CreateShopQRCode accepts only an immutable short shop code; the caller owns authorization, deduplication and official Files persistence.
func (s *Client) CreateShopQRCode(ctx context.Context, code string) (QRCode, error) {
	if code == "" || len(code) > 30 {
		return QRCode{}, domain.Invalid()
	}
	for _, value := range code {
		if (value < 'a' || value > 'z') && (value < 'A' || value > 'Z') && (value < '0' || value > '9') && value != '-' && value != '_' {
			return QRCode{}, domain.Invalid()
		}
	}
	page := s.config.Wechat.QRCodePage
	if strings.HasPrefix(page, "/") || strings.ContainsAny(page, "?#\r\n") {
		return QRCode{}, domain.Unavailable(nil)
	}
	token, err := s.stableWechatToken(ctx)
	if err != nil {
		return QRCode{}, err
	}
	request := struct {
		Scene string `json:"scene"`
		Page  string `json:"page,omitempty"`
		Check bool   `json:"check_path"`
		Width int    `json:"width"`
	}{"s=" + code, page, true, 430}
	body, err := json.Marshal(request)
	if err != nil {
		return QRCode{}, domain.Invalid()
	}
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	target := strings.TrimRight(s.config.Wechat.IdentityBaseURL, "/") + "/wxa/getwxacodeunlimit?access_token=" + url.QueryEscape(token)
	data, responseHeaders, status, err := s.remote(ctx, http.MethodPost, target, bytes.NewReader(body), headers)
	if err != nil {
		return QRCode{}, err
	}
	if status != http.StatusOK {
		return QRCode{}, domain.Unavailable(nil)
	}
	// Error JSON must never enter Files as an alleged QR image, even if upstream mislabeled its HTTP content type.
	typeHeader := strings.ToLower(strings.TrimSpace(strings.SplitN(responseHeaders.Get("Content-Type"), ";", 2)[0]))
	detected := http.DetectContentType(data)
	if (typeHeader != "image/png" && typeHeader != "image/jpeg") || detected != typeHeader {
		return QRCode{}, domain.Unavailable(nil)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 1280 || config.Height > 1280 || (format != "png" && format != "jpeg") {
		return QRCode{}, domain.Unavailable(nil)
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return QRCode{}, domain.Unavailable(nil)
	}
	return QRCode{Bytes: data, ContentType: typeHeader}, nil
}
