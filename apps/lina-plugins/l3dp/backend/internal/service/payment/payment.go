// Package payment coordinates persisted Sanrun payment attempts and original full refunds without coupling payment to a login provider.
package payment

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
)

// Config defines deployment-owned trusted proxies; merchant credentials belong to the protocol owner.
type Config struct {
	TrustedProxyCIDRs []string `json:"trustedProxyCidrs"`
}

// Channel is the payment attempt's immutable Sanrun transaction scenario.
type Channel = integration.PaymentChannel

// CreateInput contains a selected protocol and an address derived by the HTTP adapter, never a JSON payer identity.
type CreateInput struct {
	WechatCode string
	Channel    Channel
	ClientIP   string
}

// Payment projects current local status and short-lived gateway credentials without exposing merchant secrets.
type Payment struct {
	JSAPI     *integration.JSAPICredential `json:"jsapi,omitempty" dc:"仅正式微信内支付创建时返回，查单不返回" eg:"{}"`
	Channel   Channel                      `json:"channel" dc:"支付方式：jsapi微信内支付、wx_native微信扫码、ali_wap支付宝网页" eg:"wx_native"`
	CodeURL   string                       `json:"codeUrl,omitempty" dc:"仅创建接口返回的微信扫码地址；展示二维码不代表付款成功" eg:"weixin://wxpay/bizpayurl?pr=example"`
	PayURL    string                       `json:"payUrl,omitempty" dc:"仅创建接口返回的支付宝HTTPS网页地址；返回页面不代表付款成功" eg:"https://openapi.alipay.com/gateway.do"`
	Sandbox   bool                         `json:"sandbox" dc:"true为不涉及真实资金的沙箱凭据，不得调起真实支付" eg:"false"`
	ID        int64                        `json:"id" dc:"业务记录主键" eg:"1"`
	Number    string                       `json:"paymentNo" dc:"本系统商户支付单号，查询及重试保持原号" eg:"P20261130001"`
	OrderID   int64                        `json:"orderId" dc:"所属订单主键" eg:"1"`
	Status    string                       `json:"status" dc:"支付状态：created已创建、waiting待支付、unknown待核实、success已核实收款、closed已关闭、failed失败；关闭或失败后仍可能收到迟到收款事实" eg:"waiting"`
	AmountFen int64                        `json:"amountFen" dc:"支付总金额，须等于订单应付，整数分" eg:"120"`
	PaidAt    int64                        `json:"paidAt" dc:"本系统首次核实收款时刻，非渠道发生时间；Unix timestamp in milliseconds，0表示未核实" eg:"1795996800000"`
}

// Refund exposes business reconciliation state to authorized platform operators without exposing payment credentials.
type Refund struct {
	OrderID          int64  `json:"orderId" dc:"原退款所属订单" eg:"1"`
	Number           string `json:"refundNo" dc:"原始本系统退款单号，人工核对后仍保留" eg:"R20261130001"`
	Status           string `json:"status" dc:"pending待提交、processing处理中、unknown待核实、failed确认失败待人工处理、success已核实全额退款" eg:"failed"`
	AmountFen        int64  `json:"amountFen" dc:"原单全额退款金额，整数分" eg:"120"`
	Reason           string `json:"reason" dc:"完整原始退款原因" eg:"审图不通过"`
	Error            string `json:"error" dc:"最近处理说明；确认失败停止自动查询" eg:"支付平台确认退款失败，请平台人工核对"`
	ResolutionNumber string `json:"resolutionRefundNo" dc:"人工核实成功的支付平台退款商户单号，未核对为空" eg:""`
	Version          int    `json:"version" dc:"退款并发版本，人工核对时原样提交" eg:"2"`
}

// Service owns local correlation and amount verification, leaving cryptographic protocol work to integration.
type Service interface {
	// PlatformRefund requires whole-platform order-read permission and reads one existing refund without provider side effects.
	PlatformRefund(ctx context.Context, orderID int64) (Refund, error)
	// ReconcileRefund requires financial-payout and order-read permissions, a current failed-refund version and a verified same-payment full-success provider number; it never issues refunds.
	ReconcileRefund(ctx context.Context, orderID int64, version int, number string) error
	// JSAPIAppID returns only the public account ID, or empty when JSAPI is unavailable.
	JSAPIAppID(ctx context.Context) string
	// Create authorizes an owned order and requires a one-use OAuth code only for JSAPI.
	Create(context.Context, int64, CreateInput) (Payment, error)
	// PayerIP derives an address from the socket peer and an explicitly trusted proxy chain.
	PayerIP(context.Context, string, http.Header) (string, error)
	// Get queries one owned payment and reconciles uncertain external state using the original merchant number.
	Get(context.Context, string) (Payment, error)
	// Close queries then closes the current owned unpaid attempt; canonical absence retires only a never-acknowledged attempt, while uncertainty and receipts prevent cancellation.
	Close(context.Context, int64) error
	// ApplyPayment accepts only a result already authenticated by integration; each new successful receipt
	// records customer activity in the same transaction, while already-applied receipts remain idempotent.
	ApplyPayment(context.Context, integration.PaymentResult) error
	// ApplyRefund accepts only a verified original full-refund result and atomically completes the commercial refund.
	ApplyRefund(context.Context, integration.RefundResult) error
	// EnqueueRefund wakes the persisted refund after a successful local transaction. Recovery covers missed submissions.
	EnqueueRefund(ctx context.Context, orderID int64)
	// ProcessRefunds reconciles due refunds independently from expired orders and payment queries.
	ProcessRefunds(context.Context, int) error
	// ProcessExpired verifies overdue orders and closes their outstanding attempts under a separate system deadline.
	ProcessExpired(context.Context, int) error
	// ProcessPending reconciles current payments and closes outstanding attempts of paid orders.
	ProcessPending(context.Context, int) error
}

// serviceImpl shares startup authorization, protocol and transactional activity owners; it owns neither identity storage nor credentials.
type serviceImpl struct {
	access         access.Service
	remote         integration.Service
	activity       orderactivity.Service
	trustedProxies []netip.Prefix
	immediateSlots chan struct{}
}

var _ Service = (*serviceImpl)(nil)

// New validates all startup dependencies while allowing deployment credentials to remain absent until call time.
func New(a access.Service, r integration.Service, activity orderactivity.Service, c Config) (Service, error) {
	if a == nil || r == nil || activity == nil {
		return nil, gerror.New("payment requires access, the shared protocol client and order activity")
	}
	var trusted []netip.Prefix
	for _, raw := range c.TrustedProxyCIDRs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, gerror.New("invalid payment trusted proxy CIDR")
		}
		trusted = append(trusted, prefix.Masked())
	}
	return &serviceImpl{access: a, remote: r, activity: activity, trustedProxies: trusted, immediateSlots: make(chan struct{}, 16)}, nil
}

// utcNow is kept explicit at each business fact boundary.
func utcNow() time.Time { return time.Now().UTC() }
