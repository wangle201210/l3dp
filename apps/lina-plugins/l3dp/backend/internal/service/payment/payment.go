// Package payment coordinates persisted WeChat payment attempts and full refunds through the official identity domain.
package payment

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/plugincap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-linapro-extlogin-core/backend/cap/extidcap"
)

// Provider is the plugin-owned verified WeChat identity namespace; subject includes the official-account app ID.
const Provider = "l3dp-wechat"

// Config binds payment to its configured app; it never accepts payer identity from a request body.
type Config struct {
	AppID             string
	TrustedProxyCIDRs []string `json:"trustedProxyCidrs"`
}

// Channel is the payment attempt's immutable official transaction scenario.
type Channel = integration.PaymentChannel

// CreateInput contains a selected protocol and an address derived by the HTTP adapter, never a JSON payer identity.
type CreateInput struct {
	Channel  Channel
	ClientIP string
}

// Payment projects current local status and optionally the official client invocation parameters.
type Payment struct {
	Channel    Channel           `json:"channel" dc:"支付场景：jsapi公众号内支付、h5微信外支付" eg:"h5"`
	H5URL      string            `json:"h5Url,omitempty" dc:"微信签名响应的短期H5调起地址；返回页面不代表支付成功" eg:"https://wx.tenpay.com/cgi-bin/mmpayweb-bin/checkmweb?prepay_id=example"`
	ID         int64             `json:"id" dc:"业务记录主键" eg:"1"`
	Number     string            `json:"paymentNo" dc:"微信支付业务单号，查询及恢复使用原号" eg:"P20261130001"`
	OrderID    int64             `json:"orderId" dc:"所属订单主键" eg:"1"`
	Status     string            `json:"status" dc:"支付状态：created已创建、waiting待支付、unknown待核实、success已付款、closed已关闭、failed失败" eg:"waiting"`
	AmountFen  int64             `json:"amountFen" dc:"支付总金额，须等于订单应付，整数分" eg:"120"`
	PaidAt     int64             `json:"paidAt" dc:"业务时间点，Unix timestamp in milliseconds；0表示尚未发生" eg:"1795996800000"`
	Parameters map[string]string `json:"parameters,omitempty" dc:"微信JSAPI原始调用参数；仅发起成功时返回" eg:"{}"`
}

// Service owns local correlation and amount verification, leaving cryptographic protocol work to integration.
type Service interface {
	// Create starts or returns the single active owned order payment and uses a verified app-scoped payer identity.
	Create(context.Context, int64, CreateInput) (Payment, error)
	// PayerIP derives an address from the socket peer and an explicitly trusted proxy chain.
	PayerIP(context.Context, string, http.Header) (string, error)
	// Get queries one owned payment and reconciles uncertain external state using the original merchant number.
	Get(context.Context, string) (Payment, error)
	// Close queries then closes the current owned unpaid attempt before callers can cancel the commercial order.
	Close(context.Context, int64) error
	// ApplyPayment accepts only a result already authenticated by the integration verifier or query client.
	ApplyPayment(context.Context, integration.PaymentResult) error
	// ApplyRefund accepts only a verified original full-refund result and atomically completes the commercial refund.
	ApplyRefund(context.Context, integration.RefundResult) error
	// ProcessPending reconciles bounded expired orders, payments and refunds under a 45-second system budget without user context or invented provider facts.
	ProcessPending(context.Context, int) error
}

// serviceImpl shares startup identity, provider enablement and protocol clients rather than copying identity storage.
type serviceImpl struct {
	access         access.Service
	remote         integration.Service
	identities     extidcap.Service
	plugins        plugincap.Service
	config         Config
	trustedProxies []netip.Prefix
}

var _ Service = (*serviceImpl)(nil)

// New validates all startup dependencies while allowing deployment credentials to remain absent until call time.
func New(a access.Service, r integration.Service, ids extidcap.Service, p plugincap.Service, c Config) (Service, error) {
	if a == nil || r == nil || ids == nil || p == nil {
		return nil, gerror.New("payment requires access, protocol, official identity and plugin governance")
	}
	var trusted []netip.Prefix
	for _, raw := range c.TrustedProxyCIDRs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, gerror.New("invalid payment trusted proxy CIDR")
		}
		trusted = append(trusted, prefix.Masked())
	}
	return &serviceImpl{access: a, remote: r, identities: ids, plugins: p, config: c, trustedProxies: trusted}, nil
}

// utcNow is kept explicit at each business fact boundary.
func utcNow() time.Time { return time.Now().UTC() }
