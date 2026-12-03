// This file verifies SF cloud-print push signatures and bounded PDF documents before business persistence.
// COM_PUSH_CLOUD_PRINT_WAYBILLS signs the URL-encoded concatenation of decoded msgData, timestamp and the current checkword.

package protocol

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"lina-plugin-l3dp/backend/internal/domain"
)

const (
	// MaxWaybillBytes bounds one decoded PDF; callers must not persist larger callback documents.
	MaxWaybillBytes = 5 * 1024 * 1024
	// MaxWaybillCallbackBytes bounds the raw form body, including percent-encoded Base64 and metadata.
	MaxWaybillCallbackBytes = 24 * 1024 * 1024
	// sfPushWaybills is the official cloud-print document notification service, separate from route pushes.
	sfPushWaybills sfService = "COM_PUSH_CLOUD_PRINT_WAYBILLS"
)

// WaybillDocument contains only authenticated SF document facts. Metadata is opaque and must never become a storage path.
// Callers own shipment authorization, file persistence and document idempotency; unsigned request IDs are deliberately excluded.
type WaybillDocument struct {
	WaybillNo    string
	FileName     string
	TemplateCode string
	SeqNo        int
	AreaNo       int
	PageNo       int
	Content      []byte
}

// VerifyWaybill authenticates the original decoded form before parsing or decoding its bounded PDF.
// SF specifies no timestamp freshness window; callers must deduplicate persisted document facts, never requestID or nonce.
// Missing credentials return unavailable; malformed or unauthenticated input returns a safe invalid-request error without raw data.
func (s *Client) VerifyWaybill(_ context.Context, headers http.Header, body []byte) (WaybillDocument, error) {
	if s.config.SF.PartnerID == "" || s.config.SF.Checkword == "" {
		return WaybillDocument{}, domain.Unavailable(nil)
	}
	fields, err := sfWaybillForm(headers, body)
	if err != nil {
		return WaybillDocument{}, err
	}
	expected := sfWaybillDigest(fields.Get("msgData"), fields.Get("timestamp"), s.config.SF.Checkword)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(fields.Get("msgDigest"))) != 1 {
		return WaybillDocument{}, domain.Invalid()
	}
	return sfWaybillDocument(fields.Get("msgData"))
}

// sfWaybillDigest applies the push's standard URL encoding before binary-MD5/Base64, independently of outbound simple-MD5.
// Java URLEncoder preserves '*', encodes spaces as '+' and '~' as "%7E"; the entire concatenation is encoded once.
func sfWaybillDigest(data, timestamp, checkword string) string {
	encoded := strings.ReplaceAll(url.QueryEscape(data+timestamp+checkword), "~", "%7E")
	encoded = strings.ReplaceAll(encoded, "%2A", "*")
	digest := md5.Sum([]byte(encoded))
	return base64.StdEncoding.EncodeToString(digest[:])
}

// sfWaybillForm rejects ambiguous form fields and unsupported encodings without trusting any unsigned envelope identity.
func sfWaybillForm(headers http.Header, body []byte) (url.Values, error) {
	if len(body) == 0 || len(body) > MaxWaybillCallbackBytes || !utf8.Valid(body) || len(headers.Values("Content-Type")) != 1 {
		return nil, domain.Invalid()
	}
	mediaType, parameters, err := mime.ParseMediaType(headers.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" || (parameters["charset"] != "" && !strings.EqualFold(parameters["charset"], "UTF-8")) {
		return nil, domain.Invalid()
	}
	fields, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, domain.Invalid()
	}
	for key, values := range fields {
		if len(values) != 1 || !utf8.ValidString(key) || !utf8.ValidString(values[0]) {
			return nil, domain.Invalid()
		}
		switch key {
		case "logisticID", "serviceCode", "requestID", "timestamp", "msgDigest", "msgData", "nonce":
		default:
			return nil, domain.Invalid()
		}
	}
	if fields.Get("logisticID") != "SF" || fields.Get("serviceCode") != string(sfPushWaybills) || !sfWaybillText(fields.Get("requestID"), 40) || fields.Get("msgData") == "" || fields.Get("msgDigest") == "" {
		return nil, domain.Invalid()
	}
	if _, err = sfWaybillPositive(fields.Get("timestamp"), 63); err != nil {
		return nil, err
	}
	return fields, nil
}

// sfWaybillFields permits a single flat JSON object and preserves scalar number/string types while rejecting duplicate decoded keys.
func sfWaybillFields(data string) (map[string]any, error) {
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

// sfWaybillDocument validates authenticated metadata and only then allocates the bounded decoded PDF.
func sfWaybillDocument(data string) (WaybillDocument, error) {
	fields, err := sfWaybillFields(data)
	if err != nil {
		return WaybillDocument{}, err
	}
	var (
		waybill, _  = fields["waybillNo"].(string)
		fileName, _ = fields["fileName"].(string)
		template, _ = fields["templateCode"].(string)
		fileType, _ = fields["fileType"].(string)
		encoded, _  = fields["content"].(string)
	)
	if !cleanNumber(waybill, 64) || !sfWaybillText(fileName, 255) || !sfWaybillText(template, 128) || fileType != "pdf" || encoded == "" || len(encoded) > base64.StdEncoding.EncodedLen(MaxWaybillBytes) || strings.ContainsAny(encoded, "\r\n") {
		return WaybillDocument{}, domain.Invalid()
	}
	var document = WaybillDocument{WaybillNo: waybill, FileName: fileName, TemplateCode: template}
	for key, target := range map[string]*int{"seqNo": &document.SeqNo, "areaNo": &document.AreaNo, "pageNo": &document.PageNo} {
		var scalar string
		switch value := fields[key].(type) {
		case string:
			scalar = value
		case json.Number:
			scalar = string(value)
		default:
			return WaybillDocument{}, domain.Invalid()
		}
		number, err := sfWaybillPositive(scalar, 14)
		if err != nil || number > 10000 {
			return WaybillDocument{}, domain.Invalid()
		}
		*target = int(number)
	}
	content, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(content) > MaxWaybillBytes || !bytes.HasPrefix(content, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(content), []byte("%%EOF")) {
		return WaybillDocument{}, domain.Invalid()
	}
	document.Content = content
	return document, nil
}

// sfWaybillPositive accepts positive ASCII decimal integers without signs, whitespace or exponent notation.
func sfWaybillPositive(value string, bits int) (uint64, error) {
	if value == "" {
		return 0, domain.Invalid()
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return 0, domain.Invalid()
		}
	}
	number, err := strconv.ParseUint(value, 10, bits)
	if err != nil || number == 0 {
		return 0, domain.Invalid()
	}
	return number, nil
}

// sfWaybillText bounds opaque metadata and excludes path separators and control characters before it reaches persistence.
func sfWaybillText(value string, maxBytes int) bool {
	return value != "" && len(value) <= maxBytes && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "/\\") && !strings.ContainsFunc(value, unicode.IsControl)
}
