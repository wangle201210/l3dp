// This file enforces transport timeouts, endpoint restrictions and bounded sanitized third-party responses.

package protocol

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gogf/gf/v2/errors/gerror"
	"io"
	"lina-plugin-l3dp/backend/internal/domain"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// safeEndpoint forbids plaintext production credentials and request-controlled protocol schemes.
func safeEndpoint(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
}

// remote uses one inherited context and never returns URL-bearing transport errors that could leak identity secrets.
func (s *Client) remote(ctx context.Context, method, target string, body io.Reader, headers http.Header) ([]byte, http.Header, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, nil, 0, domain.Invalid()
	}
	req.Header = headers.Clone()
	req.Header.Set("User-Agent", "l3dp/1")
	response, err := s.http.Do(req)
	if err != nil {
		return nil, nil, 0, domain.Unavailable(gerror.New("third-party HTTP operation failed"))
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024+1))
	closeErr := response.Body.Close()
	if readErr != nil || closeErr != nil || len(data) > 2*1024*1024 {
		return nil, nil, 0, domain.Unavailable(gerror.New("invalid third-party response body"))
	}
	return data, response.Header, response.StatusCode, nil
}

// cleanNumber accepts printable merchant identifiers without URL path/query delimiter ambiguity.
func cleanNumber(number string, maxBytes int) bool {
	return number != "" && len(number) <= maxBytes && !strings.ContainsAny(number, "/?#\n\r\t\x00")
}

// nonce produces a fresh, unpredictable identifier for every gateway and SF request.
func nonce() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", domain.Unavailable(err)
	}
	return hex.EncodeToString(data), nil
}

// flatJSONFields permits a single flat JSON object and preserves scalar number/string types while rejecting duplicate decoded keys.
func flatJSONFields(data string) (map[string]any, error) {
	var (
		decoder = json.NewDecoder(strings.NewReader(data))
		fields  = make(map[string]any)
	)
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, domain.Invalid()
	}
	for decoder.More() {
		token, err = decoder.Token()
		if err != nil {
			return nil, domain.Invalid()
		}
		key, ok := token.(string)
		if !ok {
			return nil, domain.Invalid()
		}
		if _, exists := fields[key]; exists {
			return nil, domain.Invalid()
		}
		value, err := decoder.Token()
		if err != nil {
			return nil, domain.Invalid()
		}
		switch value.(type) {
		case string, json.Number:
			fields[key] = value
		default:
			return nil, domain.Invalid()
		}
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, domain.Invalid()
	}
	if _, err = decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, domain.Invalid()
	}
	return fields, nil
}
