// This file implements ordinary-merchant JSAPI payment, query, close and full-refund APIs with verified responses.
// Primary JSAPI reference: https://pay.wechatpay.cn/doc/v3/merchant/4012791856

package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/domain"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type wxAmount struct {
	Total      int64  `json:"total"`
	PayerTotal int64  `json:"payer_total,omitzero"`
	Refund     int64  `json:"refund,omitzero"`
	Currency   string `json:"currency,omitempty"`
}

// wxPaymentState and wxRefundState preserve the official provider vocabulary at the protocol boundary.
type wxPaymentState string
type wxRefundState string

const (
	wxPaymentSuccess    wxPaymentState = "SUCCESS"
	wxPaymentNotPaid    wxPaymentState = "NOTPAY"
	wxPaymentUserPaying wxPaymentState = "USERPAYING"
	wxPaymentClosed     wxPaymentState = "CLOSED"
	wxPaymentRevoked    wxPaymentState = "REVOKED"
	wxPaymentError      wxPaymentState = "PAYERROR"
	wxRefundSuccess     wxRefundState  = "SUCCESS"
	wxRefundProcessing  wxRefundState  = "PROCESSING"
	wxRefundClosed      wxRefundState  = "CLOSED"
	wxRefundAbnormal    wxRefundState  = "ABNORMAL"
)

type wxPayment struct {
	AppID         string         `json:"appid"`
	MerchantID    string         `json:"mchid"`
	Number        string         `json:"out_trade_no"`
	State         wxPaymentState `json:"trade_state"`
	TransactionID string         `json:"transaction_id"`
	SuccessTime   string         `json:"success_time"`
	Amount        wxAmount       `json:"amount"`
}
type wxRefund struct {
	MerchantID    string        `json:"mchid"`
	Number        string        `json:"out_refund_no"`
	PaymentNumber string        `json:"out_trade_no"`
	State         wxRefundState `json:"status"`
	NotifyState   wxRefundState `json:"refund_status"`
	RefundID      string        `json:"refund_id"`
	SuccessTime   string        `json:"success_time"`
	Amount        wxAmount      `json:"amount"`
}

// paymentConfigured requires verified-response capability as well as merchant signing credentials.
func (s *Client) paymentConfigured() bool {
	c := s.config.Wechat
	return c.AppID != "" && c.MerchantID != "" && c.MerchantSerial != "" && s.merchantKey != nil && len(s.platformKeys) > 0
}

// wxRequest signs exact path/query/body bytes; no redirect or retry can silently create another merchant operation.
func (s *Client) wxRequest(ctx context.Context, method, path string, input any, output any) error {
	if !s.paymentConfigured() {
		return domain.Unavailable(nil)
	}
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return domain.Invalid()
		}
	}
	random, err := nonce()
	if err != nil {
		return err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	signed, err := s.signWechat(method + "\n" + path + "\n" + timestamp + "\n" + random + "\n" + string(body) + "\n")
	if err != nil {
		return err
	}
	c := s.config.Wechat
	headers := make(http.Header)
	headers.Set("Accept", "application/json")
	headers.Set("Content-Type", "application/json")
	headers.Set("Authorization", fmt.Sprintf(`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",signature="%s",timestamp="%s",serial_no="%s"`, c.MerchantID, random, signed, timestamp, c.MerchantSerial))
	data, responseHeaders, status, err := s.remote(ctx, method, strings.TrimRight(c.APIBaseURL, "/")+path, bytes.NewReader(body), headers)
	if err != nil {
		return err
	}
	if err = s.verifyWechat(responseHeaders, data); err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return domain.Unavailable(gerror.New("WeChat Pay rejected the API request"))
	}
	if output != nil {
		if err = json.Unmarshal(data, output); err != nil {
			return domain.Unavailable(gerror.New("invalid WeChat Pay response"))
		}
	}
	return nil
}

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

// CreatePayment signs both the server request and the official client invocation parameter message.
func (s *Client) CreatePayment(ctx context.Context, in PaymentRequest) (PaymentCreated, error) {
	c := s.config.Wechat
	if !cleanNumber(in.Number, 32) || in.AmountFen <= 0 || in.Description == "" || len(in.Description) > 127 {
		return PaymentCreated{}, domain.Invalid()
	}
	if c.PaymentNotifyURL == "" || !safeEndpoint(c.PaymentNotifyURL) {
		return PaymentCreated{}, domain.Unavailable(nil)
	}
	if in.Channel == ChannelH5 {
		return s.createH5Payment(ctx, in)
	}
	if in.Channel != ChannelJSAPI || in.OpenID == "" {
		return PaymentCreated{}, domain.Invalid()
	}
	request := struct {
		AppID       string   `json:"appid"`
		MerchantID  string   `json:"mchid"`
		Description string   `json:"description"`
		Number      string   `json:"out_trade_no"`
		NotifyURL   string   `json:"notify_url"`
		Amount      wxAmount `json:"amount"`
		Payer       struct {
			OpenID string `json:"openid"`
		} `json:"payer"`
	}{AppID: c.AppID, MerchantID: c.MerchantID, Description: in.Description, Number: in.Number, NotifyURL: c.PaymentNotifyURL, Amount: wxAmount{Total: in.AmountFen, Currency: "CNY"}}
	request.Payer.OpenID = in.OpenID
	var response struct {
		PrepayID string `json:"prepay_id"`
	}
	if err := s.wxRequest(ctx, http.MethodPost, "/v3/pay/transactions/jsapi", request, &response); err != nil {
		return PaymentCreated{}, err
	}
	if response.PrepayID == "" {
		return PaymentCreated{}, domain.Unavailable(nil)
	}
	random, err := nonce()
	if err != nil {
		return PaymentCreated{}, err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	pkg := "prepay_id=" + response.PrepayID
	signature, err := s.signWechat(c.AppID + "\n" + timestamp + "\n" + random + "\n" + pkg + "\n")
	if err != nil {
		return PaymentCreated{}, err
	}
	return PaymentCreated{PrepayID: response.PrepayID, Parameters: map[string]string{"appId": c.AppID, "timeStamp": timestamp, "nonceStr": random, "package": pkg, "signType": "RSA", "paySign": signature}}, nil
}

// QueryPayment verifies ordinary-merchant ownership on each successful transaction query.
func (s *Client) QueryPayment(ctx context.Context, number string) (PaymentResult, error) {
	if !cleanNumber(number, 32) {
		return PaymentResult{}, domain.Invalid()
	}
	path := "/v3/pay/transactions/out-trade-no/" + url.PathEscape(number) + "?mchid=" + url.QueryEscape(s.config.Wechat.MerchantID)
	var reply wxPayment
	if err := s.wxRequest(ctx, http.MethodGet, path, nil, &reply); err != nil {
		return PaymentResult{}, err
	}
	if reply.Number != number {
		return PaymentResult{}, domain.Conflict()
	}
	return s.paymentResult(reply)
}

// ClosePayment accepts only a verified successful close response; the caller must still reconcile late payment notifications.
func (s *Client) ClosePayment(ctx context.Context, number string) error {
	if !cleanNumber(number, 32) {
		return domain.Invalid()
	}
	request := struct {
		MerchantID string `json:"mchid"`
	}{s.config.Wechat.MerchantID}
	return s.wxRequest(ctx, http.MethodPost, "/v3/pay/transactions/out-trade-no/"+url.PathEscape(number)+"/close", request, nil)
}

// Refund submits a full-amount original-transaction refund and verifies the returned merchant refund identity.
func (s *Client) Refund(ctx context.Context, in RefundRequest) (RefundResult, error) {
	if !cleanNumber(in.Number, 64) || !cleanNumber(in.PaymentNumber, 32) || in.AmountFen <= 0 {
		return RefundResult{}, domain.Invalid()
	}
	notify := s.config.Wechat.RefundNotifyURL
	if notify == "" || !safeEndpoint(notify) {
		return RefundResult{}, domain.Unavailable(nil)
	}
	request := struct {
		PaymentNumber string   `json:"out_trade_no"`
		Number        string   `json:"out_refund_no"`
		Reason        string   `json:"reason"`
		NotifyURL     string   `json:"notify_url"`
		Amount        wxAmount `json:"amount"`
	}{in.PaymentNumber, in.Number, in.Reason, notify, wxAmount{Total: in.AmountFen, Refund: in.AmountFen, Currency: "CNY"}}
	var response wxRefund
	if err := s.wxRequest(ctx, http.MethodPost, "/v3/refund/domestic/refunds", request, &response); err != nil {
		return RefundResult{}, err
	}
	if response.Number != in.Number || response.PaymentNumber != in.PaymentNumber || response.Amount.Refund != in.AmountFen {
		return RefundResult{}, domain.Conflict()
	}
	return s.refundResult(response, false)
}

// QueryRefund refers to an existing merchant refund number and never creates an additional refund.
func (s *Client) QueryRefund(ctx context.Context, number string) (RefundResult, error) {
	if !cleanNumber(number, 64) {
		return RefundResult{}, domain.Invalid()
	}
	var response wxRefund
	if err := s.wxRequest(ctx, http.MethodGet, "/v3/refund/domestic/refunds/"+url.PathEscape(number), nil, &response); err != nil {
		return RefundResult{}, err
	}
	if response.Number != number {
		return RefundResult{}, domain.Conflict()
	}
	return s.refundResult(response, false)
}

// paymentResult translates only recognized provider states and validates terminal facts.
func (s *Client) paymentResult(in wxPayment) (PaymentResult, error) {
	if s.config.Wechat.MerchantID == "" || s.config.Wechat.AppID == "" || in.MerchantID != s.config.Wechat.MerchantID || in.AppID != s.config.Wechat.AppID || in.Number == "" || in.Amount.Total <= 0 || in.Amount.Currency != "CNY" {
		return PaymentResult{}, domain.Conflict()
	}
	out := PaymentResult{Number: in.Number, State: string(domain.Unknown), TransactionID: in.TransactionID, AmountFen: in.Amount.Total}
	switch in.State {
	case wxPaymentSuccess:
		out.State = string(domain.Success)
	case wxPaymentNotPaid, wxPaymentUserPaying:
		out.State = string(domain.Waiting)
	case wxPaymentClosed, wxPaymentRevoked:
		out.State = string(domain.Closed)
	case wxPaymentError:
		out.State = string(domain.Failed)
	}
	if out.State == string(domain.Success) {
		var err error
		out.PaidAt, err = time.Parse(time.RFC3339, in.SuccessTime)
		if err != nil || out.TransactionID == "" {
			return PaymentResult{}, domain.Conflict()
		}
	}
	return out, nil
}

// refundResult requires merchant identity on callback plaintext; ordinary refund API responses omit mchid by protocol.
func (s *Client) refundResult(in wxRefund, callback bool) (RefundResult, error) {
	if s.config.Wechat.MerchantID == "" || (callback && in.MerchantID != s.config.Wechat.MerchantID) || in.Number == "" || in.PaymentNumber == "" || in.Amount.Refund <= 0 || in.Amount.Total != in.Amount.Refund || in.Amount.Currency != "CNY" {
		return RefundResult{}, domain.Conflict()
	}
	state := in.State
	if callback {
		state = in.NotifyState
	}
	out := RefundResult{Number: in.Number, PaymentNumber: in.PaymentNumber, State: string(domain.Unknown), RefundID: in.RefundID, AmountFen: in.Amount.Refund}
	switch state {
	case wxRefundSuccess:
		out.State = string(domain.Success)
	case wxRefundProcessing:
		out.State = string(domain.Processing)
	case wxRefundClosed, wxRefundAbnormal:
		out.State = string(domain.Failed)
	}
	if out.State == string(domain.Success) {
		var err error
		out.RefundedAt, err = time.Parse(time.RFC3339, in.SuccessTime)
		if err != nil || out.RefundID == "" {
			return RefundResult{}, domain.Conflict()
		}
	}
	return out, nil
}

// VerifyPayment authenticates and decrypts the official transaction resource before exposing any payment facts.
func (s *Client) VerifyPayment(_ context.Context, headers http.Header, body []byte) (PaymentResult, error) {
	data, err := s.decryptWechat(headers, body, "transaction")
	if err != nil {
		return PaymentResult{}, err
	}
	var reply wxPayment
	if err = json.Unmarshal(data, &reply); err != nil {
		return PaymentResult{}, domain.Invalid()
	}
	return s.paymentResult(reply)
}

// VerifyRefund authenticates and decrypts the official refund resource with callback-specific field names.
func (s *Client) VerifyRefund(_ context.Context, headers http.Header, body []byte) (RefundResult, error) {
	data, err := s.decryptWechat(headers, body, "refund")
	if err != nil {
		return RefundResult{}, err
	}
	var reply wxRefund
	if err = json.Unmarshal(data, &reply); err != nil {
		return RefundResult{}, domain.Invalid()
	}
	return s.refundResult(reply, true)
}
