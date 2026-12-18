// This file projects Sanrun's exact integer-fen payment/refund facts; it never makes ledger transitions or trusts browser returns.
package protocol

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/domain"
	"net"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"
)

// sanrunState preserves gateway states before projecting them into the local vocabulary.
type sanrunState string

const (
	sanrunCreated    sanrunState = "created"
	sanrunPaying     sanrunState = "paying"
	sanrunProcessing sanrunState = "processing"
	sanrunSuccess    sanrunState = "success"
	sanrunFailed     sanrunState = "failed"
	sanrunClosed     sanrunState = "closed"
)

// sanrunWay retains the agreed gateway trade scenarios separately from local channels.
type sanrunWay string

const (
	sanrunJSAPI    sanrunWay = "WX_JSAPI"
	sanrunWXNative sanrunWay = "WX_NATIVE"
	sanrunAliWap   sanrunWay = "ALI_WAP"
)

// sanrunSandbox names the provider's declared test interface without treating other interfaces as payment authority.
const sanrunSandbox = "sandbox"

// sanrunOrder requires financial identity/state facts from the gateway query. The public guide elides part of the schema; missing required facts fail closed and must be confirmed in deployment sandbox integration.
type sanrunOrder struct {
	ID         string      `json:"payOrderId"`
	Number     string      `json:"mchOrderNo"`
	AppID      string      `json:"appId"`
	MerchantNo string      `json:"mchNo"`
	State      sanrunState `json:"state"`
	Amount     int64       `json:"amount"`
	IfCode     string      `json:"ifCode"`
}

// sanrunRefund retains the original-payment identifier separately from the merchant refund number. The guide elides the query schema; these required identity/amount fields must be confirmed with the provider before live activation.
type sanrunRefund struct {
	ID         string      `json:"orderId"`
	Number     string      `json:"mchRefundNo"`
	PaymentID  string      `json:"payOrderId"`
	AppID      string      `json:"appId"`
	MerchantNo string      `json:"mchNo"`
	State      sanrunState `json:"state"`
	Amount     int64       `json:"refundAmount"`
	IfCode     string      `json:"ifCode"`
}

type sanrunOrderReply struct {
	Order      sanrunOrder `json:"order"`
	Credential struct {
		JSAPICredential
		PrepayID string `json:"prepayId"`
		CodeURL  string `json:"codeUrl"`
		PayURL   string `json:"payUrl"`
		Sandbox  string `json:"sandbox"`
	} `json:"credential"`
	Pending    bool `json:"pending"`
	Idempotent bool `json:"idempotent"`
}
type sanrunRefundReply struct {
	Refund  sanrunRefund `json:"refund"`
	Pending bool         `json:"pending"`
}

// paymentProjection validates configured ownership, exact integral amount and both stable identities, including terminal states.
func (s *Client) paymentProjection(row sanrunOrder, pending bool) (PaymentResult, error) {
	c := s.config.Sanrun
	if row.AppID != c.AppID || row.MerchantNo != c.MerchantNo || !cleanNumber(row.ID, 128) || !cleanNumber(row.Number, 64) || row.Amount <= 0 || (row.IfCode == sanrunSandbox && !c.SandboxMode) {
		return PaymentResult{}, domain.Invalid()
	}
	result := PaymentResult{JSAPI: s.jsapi, Number: row.Number, TransactionID: row.ID, AmountFen: row.Amount, Sandbox: c.SandboxMode}
	switch row.State {
	case sanrunCreated:
		result.State = string(domain.Created)
	case sanrunPaying:
		result.State = string(domain.Waiting)
	case sanrunSuccess:
		result.State = string(domain.Success)
	case sanrunFailed:
		result.State = string(domain.Failed)
	case sanrunClosed:
		result.State = string(domain.Closed)
	default:
		return PaymentResult{}, domain.Invalid()
	}
	if pending {
		if result.State == string(domain.Success) || result.State == string(domain.Failed) || result.State == string(domain.Closed) {
			return PaymentResult{}, domain.Invalid()
		}
		result.State = string(domain.Unknown)
	}
	// The guide supplies no channel occurrence timestamp; this is a local verification observation only.
	if result.State == string(domain.Success) {
		result.PaidAt = time.Now().UTC()
	}
	return result, nil
}

// New receipts require a usable refund callback. Existing orders can still be queried or closed.
func (s *Client) paymentConfigured() bool {
	c := s.config.Sanrun
	return s.sanrunConfigured() && safeEndpoint(c.PaymentNotifyURL) && safeEndpoint(c.RefundNotifyURL) &&
		(c.ReturnURL == "" || safeEndpoint(c.ReturnURL))
}

// orderResult applies the same sandbox checks to creation, query and close responses.
// The credential marker can be present independently of the order's ifCode.
func (s *Client) orderResult(reply sanrunOrderReply) (PaymentResult, error) {
	switch reply.Credential.Sandbox {
	case "", "false":
	case "true":
		if !s.config.Sanrun.SandboxMode {
			return PaymentResult{}, domain.Invalid()
		}
	default:
		return PaymentResult{}, domain.Invalid()
	}
	return s.paymentProjection(reply.Order, reply.Pending)
}

// paymentAuthorization binds the preflight credential to the issuing client.
// It stays private to the protocol and is never part of a serialized request body.
type paymentAuthorization struct {
	client *Client
	token  string
}

// PreparePayment obtains the app token before reservation. No order is submitted here.
func (s *Client) PreparePayment(ctx context.Context) (PaymentRequest, error) {
	if !s.paymentConfigured() {
		return PaymentRequest{}, domain.Unavailable(nil)
	}
	token, err := s.sanrunToken(ctx, "")
	if err != nil {
		return PaymentRequest{}, err
	}
	return PaymentRequest{auth: &paymentAuthorization{client: s, token: token}}, nil
}

// CreatePayment accepts only the agreed browser channels and signs the single serialized request body.
func (s *Client) CreatePayment(ctx context.Context, in PaymentRequest) (PaymentCreated, error) {
	if !cleanNumber(in.Number, 64) || in.AmountFen <= 0 || in.Description == "" || len(in.Description) > 512 || (in.ClientIP != "" && net.ParseIP(in.ClientIP) == nil) {
		return PaymentCreated{}, domain.Invalid()
	}
	c := s.config.Sanrun
	if !s.paymentConfigured() {
		return PaymentCreated{}, domain.Unavailable(nil)
	}
	if s.jsapi != (in.Channel == ChannelJSAPI) {
		return PaymentCreated{}, domain.Invalid()
	}
	var way sanrunWay
	var extra *jsapiExtra
	switch in.Channel {
	case ChannelJSAPI:
		if s.JSAPIAppID() == "" || !cleanNumber(in.OpenID, 128) {
			return PaymentCreated{}, domain.Invalid()
		}
		way = sanrunJSAPI
		extra = &jsapiExtra{SubOpenID: in.OpenID}
	case ChannelWXNative:
		way = sanrunWXNative
	case ChannelAliWap:
		way = sanrunAliWap
	default:
		return PaymentCreated{}, domain.Invalid()
	}
	input := struct {
		Number       string      `json:"mchOrderNo"`
		Way          sanrunWay   `json:"wayCode"`
		Amount       int64       `json:"amount"`
		Subject      string      `json:"subject"`
		ClientIP     string      `json:"clientIp,omitempty"`
		NotifyURL    string      `json:"notifyUrl"`
		ReturnURL    string      `json:"returnUrl,omitempty"`
		ChannelExtra *jsapiExtra `json:"channelExtra,omitempty"`
	}{in.Number, way, in.AmountFen, in.Description, in.ClientIP, c.PaymentNotifyURL, c.ReturnURL, extra}
	var reply sanrunOrderReply
	if err := s.sanrunRequest(ctx, http.MethodPost, "/api/pay/v1/orders", input, &reply, in.auth); err != nil {
		return PaymentCreated{}, err
	}
	result, err := s.orderResult(reply)
	if err != nil || result.Number != in.Number || result.AmountFen != in.AmountFen {
		return PaymentCreated{}, domain.Invalid()
	}
	out := PaymentCreated{PrepayID: result.TransactionID, Sandbox: result.Sandbox, Result: &result}
	// A dedicated sandbox app returns placeholder credentials. Never expose or launch
	// sandbox:// values; its verified state remains observable through queries.
	if result.Sandbox {
		return out, nil
	}
	if result.State == string(domain.Waiting) {
		// Sanrun returns only the original order on an idempotent create. The
		// payment owner must confirm closure before replacing this attempt.
		if reply.Idempotent && reply.Credential.CodeURL == "" && reply.Credential.PayURL == "" && reply.Credential.JSAPICredential == (JSAPICredential{}) && reply.Credential.PrepayID == "" {
			return out, nil
		}
		if in.Channel == ChannelJSAPI {
			credential := reply.Credential.JSAPICredential
			if !credential.valid(s.JSAPIAppID(), reply.Credential.PrepayID) {
				return PaymentCreated{}, domain.Unavailable(nil)
			}
			out.JSAPI = &credential
		} else if in.Channel == ChannelWXNative {
			if !validNativeURL(reply.Credential.CodeURL) {
				return PaymentCreated{}, domain.Invalid()
			}
			out.CodeURL = reply.Credential.CodeURL
		} else {
			if !validAliURL(reply.Credential.PayURL) {
				return PaymentCreated{}, domain.Invalid()
			}
			out.PayURL = reply.Credential.PayURL
		}
	}
	return out, nil
}

// validNativeURL permits only WeChat's documented native credential, never arbitrary app links or an HTML payload.
func validNativeURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "weixin" && u.Host == "wxpay" && u.Path == "/bizpayurl" && u.User == nil && u.Fragment == "" && u.Opaque == "" && u.Query().Get("pr") != ""
}

// validAliURL permits only the exact official HTTPS gateway hosts/path configured for this ALI_WAP integration.
func validAliURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && (u.Host == "openapi.alipay.com" || u.Host == "mapi.alipay.com") && u.Path == "/gateway.do" && u.User == nil && u.Fragment == "" && u.Opaque == ""
}

// QueryPayment validates ownership on an authenticated lookup; an unknown provider state is never success.
func (s *Client) QueryPayment(ctx context.Context, number string) (PaymentResult, error) {
	if !cleanNumber(number, 64) {
		return PaymentResult{}, domain.Invalid()
	}
	var reply sanrunOrderReply
	if err := s.sanrunRequest(ctx, http.MethodGet, "/api/pay/v1/orders/"+url.PathEscape(number), nil, &reply, nil); err != nil {
		return PaymentResult{}, err
	}
	out, err := s.orderResult(reply)
	if err != nil || out.Number != number {
		return PaymentResult{}, domain.Invalid()
	}
	return out, nil
}

// ClosePayment never interprets an HTTP error as closure; the ledger owner queries 409/unknown results.
func (s *Client) ClosePayment(ctx context.Context, number string) error {
	if !cleanNumber(number, 64) {
		return domain.Invalid()
	}
	var reply sanrunOrderReply
	if err := s.sanrunRequest(ctx, http.MethodPost, "/api/pay/v1/orders/"+url.PathEscape(number)+"/close", nil, &reply, nil); err != nil {
		return err
	}
	out, err := s.orderResult(reply)
	if err != nil || out.Number != number || (out.State != string(domain.Closed) && out.State != string(domain.Failed)) {
		return domain.Unavailable(gerror.New("Sanrun has not confirmed closure"))
	}
	return nil
}

// refundProjection validates refund identity and returns the gateway payment ID without guessing a merchant payment number.
func (s *Client) refundProjection(row sanrunRefund, pending bool) (RefundResult, error) {
	c := s.config.Sanrun
	if row.AppID != c.AppID || row.MerchantNo != c.MerchantNo || !cleanNumber(row.ID, 128) || !cleanNumber(row.Number, 64) || !cleanNumber(row.PaymentID, 128) || row.Amount <= 0 || (row.IfCode == sanrunSandbox && !c.SandboxMode) {
		return RefundResult{}, domain.Invalid()
	}
	out := RefundResult{JSAPI: s.jsapi, Number: row.Number, PaymentID: row.PaymentID, RefundID: row.ID, AmountFen: row.Amount}
	switch row.State {
	case sanrunCreated:
		out.State = string(domain.Created)
	case sanrunProcessing:
		out.State = string(domain.Processing)
	case sanrunSuccess:
		out.State = string(domain.Success)
	case sanrunFailed:
		out.State = string(domain.Failed)
	default:
		return RefundResult{}, domain.Invalid()
	}
	if pending {
		if out.State == string(domain.Success) || out.State == string(domain.Failed) {
			return RefundResult{}, domain.Invalid()
		}
		out.State = string(domain.Unknown)
	}
	if out.State == string(domain.Success) {
		out.RefundedAt = time.Now().UTC()
	}
	return out, nil
}

// Refund submits the caller's immutable full amount. Partial-refund policy stays with the ledger owner.
func (s *Client) Refund(ctx context.Context, in RefundRequest) (RefundResult, error) {
	if !cleanNumber(in.Number, 64) || !cleanNumber(in.PaymentNumber, 64) || in.AmountFen <= 0 || !utf8.ValidString(in.Reason) || utf8.RuneCountInString(in.Reason) > 1000 {
		return RefundResult{}, domain.Invalid()
	}
	c := s.config.Sanrun
	if !safeEndpoint(c.RefundNotifyURL) {
		return RefundResult{}, domain.Unavailable(nil)
	}
	// Keep the existing local 1000-byte outbound budget, not an asserted provider
	// limit: the public guide does not specify one. Only this wire copy is shortened;
	// the ledger owner's complete reason remains unchanged. Never split UTF-8 bytes.
	reason := in.Reason
	if len(reason) > 1000 {
		end := 1000
		for !utf8.RuneStart(reason[end]) {
			end--
		}
		reason = reason[:end]
	}
	input := struct {
		Number        string `json:"mchRefundNo"`
		PaymentNumber string `json:"mchOrderNo"`
		Amount        int64  `json:"refundAmount"`
		Reason        string `json:"reason"`
		NotifyURL     string `json:"notifyUrl"`
	}{in.Number, in.PaymentNumber, in.AmountFen, reason, c.RefundNotifyURL}
	var reply sanrunRefundReply
	if err := s.sanrunRequest(ctx, http.MethodPost, "/api/pay/v1/refunds", input, &reply, nil); err != nil {
		return RefundResult{}, err
	}
	out, err := s.refundProjection(reply.Refund, reply.Pending)
	if err != nil || out.Number != in.Number || out.AmountFen != in.AmountFen {
		return RefundResult{}, domain.Invalid()
	}
	out.PaymentNumber = in.PaymentNumber
	return out, nil
}

// QueryRefund uses the original merchant refund number; PaymentNumber remains empty when absent from the documented gateway projection.
func (s *Client) QueryRefund(ctx context.Context, number string) (RefundResult, error) {
	if !cleanNumber(number, 64) {
		return RefundResult{}, domain.Invalid()
	}
	var reply sanrunRefundReply
	if err := s.sanrunRequest(ctx, http.MethodGet, "/api/pay/v1/refunds/"+url.PathEscape(number), nil, &reply, nil); err != nil {
		return RefundResult{}, err
	}
	out, err := s.refundProjection(reply.Refund, reply.Pending)
	if err != nil || out.Number != number {
		return RefundResult{}, domain.Invalid()
	}
	return out, nil
}
