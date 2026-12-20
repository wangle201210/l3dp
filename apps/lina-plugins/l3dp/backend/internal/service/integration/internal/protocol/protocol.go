// Package protocol implements Sanrun payment, official-account OAuth and SF standard-service protocol clients.
// It owns no authentication sessions, business database records, retries or order state transitions.
package protocol

import (
	"encoding/json"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"net/http"
	"time"
)

// Config contains deployment-owned endpoints and credentials. Missing integration credentials fail closed at call time.
type Config struct {
	Wechat WechatConfig `json:"wechat"`

	Sanrun  SanrunConfig  `json:"sanrun"`
	SF      SFConfig      `json:"sf"`
	Timeout time.Duration `json:"timeout"`
}

// WechatConfig supplies official-account identity and messaging credentials.
type WechatConfig struct {
	AppID           string `json:"appId"`
	AppSecret       string `json:"appSecret"`
	IdentityBaseURL string `json:"identityBaseUrl"`
}

// WechatAddressConfig supplies the public parameters expected by wx.config.
type WechatAddressConfig struct {
	AppID     string `json:"appId" dc:"公众号应用 ID" eg:"wx1234567890abcdef"`
	Timestamp int64  `json:"timestamp" dc:"微信 JS-SDK 签名时间，Unix timestamp in milliseconds" eg:"1414587457000"`
	NonceStr  string `json:"nonceStr" dc:"微信 JS-SDK 签名随机串" eg:"Wm3WZYTPz0wzccnW"`
	Signature string `json:"signature" dc:"当前页面的微信 JS-SDK 签名" eg:"0f9de62fce790f9a083d5c99e95740ceb90c27ed"`
}

// WechatTemplate is the selected template definition, excluding provider examples.
type WechatTemplate struct {
	ID      string `json:"template_id"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// WechatTemplateMessage contains sensitive delivery details for one worker, never API output.
type WechatTemplateMessage struct {
	OpenID          string            `json:"-"`
	TemplateID      string            `json:"-"`
	ClientMessageID string            `json:"-"`
	Data            map[string]string `json:"-"`
}

// SanrunConfig holds the two authentication layers and fixed deployment-owned callback/return targets.
type SanrunConfig struct {
	JSAPIEnabled     bool   `json:"jsapiEnabled"` // Explicit opt-in for new JSAPI payments only.
	BaseURL          string `json:"baseUrl"`
	AppKey           string `json:"appKey"`
	AppSecret        string `json:"appSecret"`
	AppID            string `json:"appId"`
	MerchantNo       string `json:"merchantNo"`
	SignSecret       string `json:"signSecret"`
	PaymentNotifyURL string `json:"paymentNotifyUrl"`
	RefundNotifyURL  string `json:"refundNotifyUrl"`
	ReturnURL        string `json:"returnUrl"`
	SandboxMode      bool   `json:"sandboxMode"`
}

// SFConfig supplies the partner digital-signature credentials and contracted account/product settings.
type SFConfig struct {
	PartnerID   string `json:"partnerId"`
	Checkword   string `json:"checkword"`
	MonthlyCard string `json:"monthlyCard"`
	BaseURL     string `json:"baseUrl"`
	PayMethod   int    `json:"payMethod"`
}

// Identity is the verified app-scoped OAuth identity; provider access/refresh tokens are never returned.
type Identity struct {
	OpenID      string
	UnionID     string
	DisplayName string
	AvatarURL   string
}

// PaymentChannel selects the official trade scenario frozen on the local payment attempt.
type PaymentChannel string

const (
	ChannelJSAPI    PaymentChannel = "jsapi"
	ChannelWXNative PaymentChannel = "wx_native"
	ChannelAliWap   PaymentChannel = "ali_wap"
)

// PaymentRequest includes private, request-scoped authorization. Only persisted
// commercial facts are added by the ledger owner after preparation.
type PaymentRequest struct {
	auth        *paymentAuthorization
	OpenID      string `json:"-"`
	Number      string
	Channel     PaymentChannel
	ClientIP    string
	AmountFen   int64
	Description string
}

// PaymentCreated holds a gateway identity, validated browser credential and verified gateway state.
type PaymentCreated struct {
	JSAPI    *JSAPICredential
	PrepayID string
	CodeURL  string
	PayURL   string
	Sandbox  bool
	Result   *PaymentResult
}

// PaymentResult is a verified provider projection; State is normalized to the plugin's business machine vocabulary.
type PaymentResult struct {
	Sandbox       bool
	Number        string
	State         string
	TransactionID string
	AmountFen     int64
	// PaidAt is this system's verification-observation time, not an undocumented provider occurrence time.
	PaidAt time.Time
}

// RefundRequest allows only a full original-amount refund, with one stable merchant refund number.
type RefundRequest struct {
	Number        string
	PaymentNumber string
	AmountFen     int64
	Reason        string
}

// RefundResult retains the original payment number for callback/lookup correlation.
type RefundResult struct {
	Number        string
	PaymentNumber string
	// PaymentID is the gateway payOrderId when notifications do not carry the original merchant payment number.
	PaymentID string
	State     string
	RefundID  string
	AmountFen int64
	// RefundedAt is this system's verification-observation time; callers preserve their first observation.
	RefundedAt time.Time
}

// ShipmentRequest supplies official contact/package values from server-owned snapshots, never caller-assigned waybill numbers.
type ShipmentRequest struct {
	Number      string
	Product     string
	Sender      json.RawMessage
	Receiver    json.RawMessage
	Package     json.RawMessage
	PickupStart time.Time
	PickupEnd   time.Time
}

// ShipmentResult expresses only facts confirmed by an authenticated provider query or create/cancel response.
type ShipmentResult struct {
	Number            string
	State             string
	CarrierOrderNo    string
	TrackingNo        string
	Unserviceable     bool // Explicit SF screening refusal, distinct from a missing order eligible for resend.
	UnverifiedWaybill bool // A refused request returned a number without an identifiable mother waybill.
	CancellationCheck bool // Query error hint only. Never authorizes release without a positive cancellation receipt.
	PickedUpAt        time.Time
	DeliveredAt       time.Time
	Events            []ShipmentEvent
}

// ShipmentEvent is a normalized actual SF route node for idempotent persistence by the caller.
type ShipmentEvent struct {
	Key         string
	Type        string
	Code        string
	At          time.Time
	Address     string
	Description string
}

// Client shares startup-owned HTTP, governed cache and distributed lock capabilities.
// Tokens are lossy acceleration data; order/refund authority remains with the caller's ledger and authenticated gateway.
type Client struct {
	config Config
	http   *http.Client
	cache  cachecap.Service
	lock   lockcap.Service
}

// New validates startup dependencies and transport. Missing provider credentials fail closed when used.
func New(config Config, client *http.Client, cache cachecap.Service, lock lockcap.Service) (*Client, error) {
	if cache == nil || lock == nil {
		return nil, gerror.New("integration requires host cache and lock capabilities")
	}
	if config.Timeout <= 0 {
		config.Timeout = 15 * time.Second
	}
	if client == nil {
		client = &http.Client{Timeout: config.Timeout}
	}
	transport := *client
	if transport.Timeout <= 0 || transport.Timeout > config.Timeout {
		transport.Timeout = config.Timeout
	}
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if config.Wechat.IdentityBaseURL == "" {
		config.Wechat.IdentityBaseURL = "https://api.weixin.qq.com"
	}
	if config.Sanrun.BaseURL == "" {
		config.Sanrun.BaseURL = "https://apipay.sanrun.fun"
	}
	if config.SF.BaseURL == "" {
		config.SF.BaseURL = "https://bspgw.sf-express.com/std/service"
	}
	if config.SF.PayMethod == 0 {
		config.SF.PayMethod = 1
	}
	if !safeEndpoint(config.Wechat.IdentityBaseURL) || !safeEndpoint(config.Sanrun.BaseURL) || !safeEndpoint(config.SF.BaseURL) {
		return nil, gerror.New("integration endpoints require HTTPS, except loopback test servers")
	}
	return &Client{config: config, http: &transport, cache: cache, lock: lock}, nil
}
