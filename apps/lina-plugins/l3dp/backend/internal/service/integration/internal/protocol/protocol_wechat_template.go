// This file sends official-account template notifications. It never uses or returns OAuth tokens.
// References: https://developers.weixin.qq.com/doc/service/api/notify/template/api_sendtemplatemessage
// and https://developers.weixin.qq.com/doc/service/api/notify/template/api_getalltemplates.html

package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"lina-plugin-l3dp/backend/internal/domain"
)

// WechatTemplates requests all private definitions once, excluding the default one-use subscription template.
func (s *Client) WechatTemplates(ctx context.Context) ([]WechatTemplate, error) {
	raw, _, err := s.wechatTemplateCall(ctx, http.MethodGet, "/cgi-bin/template/get_all_private_template", nil)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Templates []WechatTemplate `json:"template_list"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Templates == nil || len(reply.Templates) > 100 {
		return nil, domain.Unavailable(nil)
	}
	out := make([]WechatTemplate, 0, len(reply.Templates))
	for _, item := range reply.Templates {
		if strings.TrimSpace(item.Title) == "订阅模板消息" || strings.TrimSpace(item.Content) == "{{content.DATA}}" {
			continue
		}
		if !cleanNumber(item.ID, 128) || strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Content) == "" {
			return nil, domain.Unavailable(nil)
		}
		out = append(out, item)
	}
	return out, nil
}

// SendWechatTemplate only reports acceptance on the exact numeric success code and a positive message ID.
func (s *Client) SendWechatTemplate(ctx context.Context, in WechatTemplateMessage) (int, error) {
	for _, id := range []string{in.OpenID, in.TemplateID, in.ClientMessageID} {
		if !cleanNumber(id, 128) || !utf8.ValidString(id) || strings.IndexFunc(id, unicode.IsSpace) >= 0 {
			return 0, domain.Invalid()
		}
	}
	if len(in.Data) == 0 || len(in.Data) > 32 {
		return 0, domain.Invalid()
	}
	type field struct {
		Value string `json:"value"`
	}
	data := make(map[string]field, len(in.Data))
	for key, value := range in.Data {
		if !cleanNumber(key, 64) || len(value) > 1024 || strings.TrimSpace(value) == "" || !utf8.ValidString(value) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return 0, domain.Invalid()
		}
		data[key] = field{Value: value}
	}
	body, err := json.Marshal(struct {
		User     string           `json:"touser"`
		Template string           `json:"template_id"`
		ID       string           `json:"client_msg_id"`
		Data     map[string]field `json:"data"`
	}{in.OpenID, in.TemplateID, in.ClientMessageID, data})
	if err != nil {
		return 0, domain.Invalid()
	}
	_, code, err := s.wechatTemplateCall(ctx, http.MethodPost, "/cgi-bin/message/template/send", body)
	return code, err
}

// wechatSendCode rejects ambiguous and incomplete responses before any retry, including duplicate errcode keys.
func wechatSendCode(raw []byte) (int, error) {
	fields, err := flatJSONFields(string(raw))
	number, ok := fields["errcode"].(json.Number)
	if err != nil || !ok {
		return 0, domain.Unavailable(nil)
	}
	code, err := strconv.Atoi(number.String())
	if err != nil || strconv.Itoa(code) != number.String() {
		return 0, domain.Unavailable(nil)
	}
	if code != 0 {
		return code, nil
	}
	msg, ok := fields["msgid"].(json.Number)
	if !ok {
		return 0, domain.Unavailable(nil)
	}
	id, err := msg.Int64()
	if err != nil || id <= 0 {
		return 0, domain.Unavailable(nil)
	}
	if desc, exists := fields["errmsg"]; exists && desc != "ok" {
		return 0, domain.Unavailable(nil)
	}
	return 0, nil
}

// wechatTemplateCall retries only explicit credential rejections once, using identical request bytes.
// Uncertain transport outcomes stay with the business owner. Do not propagate raw provider messages.
func (s *Client) wechatTemplateCall(ctx context.Context, method, path string, body []byte) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	var rejected string
	for {
		token, code, err := s.wechatToken(ctx, rejected)
		if err != nil {
			return nil, code, err
		}
		target := strings.TrimRight(s.config.Wechat.IdentityBaseURL, "/") + path + "?access_token=" + url.QueryEscape(token)
		raw, _, status, err := s.remote(ctx, method, target, bytes.NewReader(body), http.Header{"Content-Type": {"application/json"}})
		if err != nil {
			return nil, 0, err
		}
		if status != http.StatusOK || !utf8.Valid(raw) {
			return nil, 0, domain.Unavailable(nil)
		}
		if method == http.MethodPost {
			code, err = wechatSendCode(raw)
			if err != nil {
				return nil, 0, err
			}
		} else {
			// The list endpoint omits errcode on a successful response.
			var reply struct {
				Code int `json:"errcode"`
			}
			if json.Unmarshal(raw, &reply) != nil {
				return nil, 0, domain.Unavailable(nil)
			}
			code = reply.Code
		}
		switch code {
		case 0:
			return raw, 0, nil
		case 40001, 40014, 42001:
			if rejected == "" {
				rejected = token
				continue
			}
		}
		return nil, code, domain.Unavailable(nil)
	}
}
