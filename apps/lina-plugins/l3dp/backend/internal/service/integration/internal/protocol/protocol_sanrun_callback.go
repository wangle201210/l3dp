// This file verifies Sanrun notification HMAC over every nonempty original string field, including unknown fields.
// No callback timestamp is specified by the provider; replay safety belongs to ledger idempotency, not an invented time window.
package protocol

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// sanrunNotificationKind separates verified callback resource types.
type sanrunNotificationKind string

const (
	sanrunPaymentNotification sanrunNotificationKind = "pay"
	sanrunRefundNotification  sanrunNotificationKind = "refund"
)

// verifiedFields rejects non-string values and duplicate keys before comparing exact lowercase HMAC in constant time.
func (s *Client) verifiedFields(body []byte, kind sanrunNotificationKind) (map[string]string, error) {
	if !s.sanrunConfigured() {
		return nil, domain.Unavailable(nil)
	}
	fields := make(map[string]string)
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, domain.Invalid()
	}
	for decoder.More() {
		keyToken, e := decoder.Token()
		if e != nil {
			return nil, domain.Invalid()
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, domain.Invalid()
		}
		if _, exists := fields[key]; exists {
			return nil, domain.Invalid()
		}
		var raw any
		if decoder.Decode(&raw) != nil {
			return nil, domain.Invalid()
		}
		value, ok := raw.(string)
		if !ok {
			return nil, domain.Invalid()
		}
		fields[key] = value
	}
	if _, err = decoder.Token(); err != nil {
		return nil, domain.Invalid()
	}
	if _, err = decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, domain.Invalid()
	}
	signature, err := hex.DecodeString(fields["sign"])
	if err != nil || len(signature) != 32 || hex.EncodeToString(signature) != fields["sign"] {
		return nil, domain.Invalid()
	}
	keys := make([]string, 0, len(fields))
	for key, value := range fields {
		if key != "sign" && value != "" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+fields[key])
	}
	expected, err := hex.DecodeString(sanrunMAC(s.config.Sanrun.SignSecret, strings.Join(parts, "&")))
	if err != nil || !hmac.Equal(signature, expected) {
		return nil, domain.Invalid()
	}
	if fields["appId"] != s.config.Sanrun.AppID || fields["mchNo"] != s.config.Sanrun.MerchantNo || fields["orderType"] != string(kind) {
		return nil, domain.Invalid()
	}
	return fields, nil
}

// callbackAmount keeps decimal integer-fen strings exact, without float conversion or accepting signs/whitespace/exponents.
func callbackAmount(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != value {
		return 0, domain.Invalid()
	}
	return n, nil
}

// VerifyPayment authenticates the payment notification before using any routing or financial fields. Caller bounds the raw body.
func (s *Client) VerifyPayment(_ context.Context, _ http.Header, body []byte) (PaymentResult, error) {
	f, err := s.verifiedFields(body, sanrunPaymentNotification)
	if err != nil {
		return PaymentResult{}, err
	}
	amount, err := callbackAmount(f["amount"])
	if err != nil {
		return PaymentResult{}, err
	}
	return s.paymentProjection(sanrunOrder{ID: f["orderId"], Number: f["mchOrderNo"], AppID: f["appId"], MerchantNo: f["mchNo"], State: sanrunState(f["state"]), Amount: amount, IfCode: f["ifCode"]}, false)
}

// VerifyRefund retains mchOrderNo as the refund number and payOrderId as PaymentID; it never fabricates PaymentNumber.
func (s *Client) VerifyRefund(_ context.Context, _ http.Header, body []byte) (RefundResult, error) {
	f, err := s.verifiedFields(body, sanrunRefundNotification)
	if err != nil {
		return RefundResult{}, err
	}
	amount, err := callbackAmount(f["amount"])
	if err != nil {
		return RefundResult{}, err
	}
	return s.refundProjection(sanrunRefund{ID: f["orderId"], Number: f["mchOrderNo"], PaymentID: f["payOrderId"], AppID: f["appId"], MerchantNo: f["mchNo"], State: sanrunState(f["state"]), Amount: amount, IfCode: f["ifCode"]}, false)
}
