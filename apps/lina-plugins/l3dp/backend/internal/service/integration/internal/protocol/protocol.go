// Package protocol implements verified WeChat Pay v3 and SF standard-service protocol clients.
// It owns no authentication sessions, business database records, retries or order state transitions.
package protocol

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"github.com/gogf/gf/v2/errors/gerror"
	"net/http"
	"time"
)

// Config contains deployment-owned endpoints and credentials. Missing integration credentials fail closed at call time.
type Config struct {
	Wechat  WechatConfig  `json:"wechat"`
	SF      SFConfig      `json:"sf"`
	Timeout time.Duration `json:"timeout"`
}

// WechatConfig supplies an ordinary merchant app, signing key and explicitly trusted platform verification keys.
type WechatConfig struct {
	AppID                  string            `json:"appId"`
	AppSecret              string            `json:"appSecret"`
	MerchantID             string            `json:"merchantId"`
	MerchantSerial         string            `json:"merchantSerial"`
	MerchantPrivateKeyPEM  string            `json:"merchantPrivateKeyPem"`
	MerchantPrivateKeyFile string            `json:"merchantPrivateKeyFile"`
	APIv3Key               string            `json:"apiV3Key"`
	PlatformKeys           map[string]string `json:"platformKeys"`
	PlatformKeyFiles       map[string]string `json:"platformKeyFiles"`
	PaymentNotifyURL       string            `json:"paymentNotifyUrl"`
	RefundNotifyURL        string            `json:"refundNotifyUrl"`
	APIBaseURL             string            `json:"apiBaseUrl"`
	IdentityBaseURL        string            `json:"identityBaseUrl"`
	H5SceneName            string            `json:"h5SceneName"`
	H5SiteURL              string            `json:"h5SiteUrl"`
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
	OpenID  string
	UnionID string
}

// PaymentChannel selects the official trade scenario frozen on the local payment attempt.
type PaymentChannel string

const (
	ChannelJSAPI PaymentChannel = "jsapi"
	ChannelH5    PaymentChannel = "h5"
)

// PaymentRequest is populated only from a persisted local commercial order.
type PaymentRequest struct {
	Number      string
	Channel     PaymentChannel
	OpenID      string
	ClientIP    string
	AmountFen   int64
	Description string
}

// PaymentCreated contains the official prepay reference and JSAPI parameters to sign client invocation.
type PaymentCreated struct {
	PrepayID   string
	Parameters map[string]string
	H5URL      string
}

// PaymentResult is a verified provider projection; State is normalized to the plugin's business machine vocabulary.
type PaymentResult struct {
	Number        string
	State         string
	TransactionID string
	AmountFen     int64
	PaidAt        time.Time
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
	State         string
	RefundID      string
	AmountFen     int64
	RefundedAt    time.Time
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
	Number         string
	State          string
	CarrierOrderNo string
	TrackingNo     string
	PickedUpAt     time.Time
	DeliveredAt    time.Time
	Events         []ShipmentEvent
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

// Client keeps one startup-created HTTP client and immutable parsed verification keys.
type Client struct {
	config               Config
	http                 *http.Client
	merchantKey          *rsa.PrivateKey
	platformKeys         map[string]*rsa.PublicKey
	platformCertificates map[string]*x509.Certificate
}

// New initializes protocol clients with explicit HTTP injection for tests and shared startup ownership.
func New(config Config, client *http.Client) (*Client, error) {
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
	if config.Wechat.APIBaseURL == "" {
		config.Wechat.APIBaseURL = "https://api.mch.weixin.qq.com"
	}
	if config.Wechat.IdentityBaseURL == "" {
		config.Wechat.IdentityBaseURL = "https://api.weixin.qq.com"
	}
	if config.SF.BaseURL == "" {
		config.SF.BaseURL = "https://sfapi.sf-express.com/std/service"
	}
	if config.SF.PayMethod == 0 {
		config.SF.PayMethod = 1
	}
	if !safeEndpoint(config.Wechat.APIBaseURL) || !safeEndpoint(config.Wechat.IdentityBaseURL) || !safeEndpoint(config.SF.BaseURL) {
		return nil, gerror.New("integration endpoints require HTTPS, except loopback test servers")
	}
	s := &Client{config: config, http: &transport, platformKeys: make(map[string]*rsa.PublicKey), platformCertificates: make(map[string]*x509.Certificate)}
	if err := s.loadWechatKeys(); err != nil {
		return nil, err
	}
	return s, nil
}
