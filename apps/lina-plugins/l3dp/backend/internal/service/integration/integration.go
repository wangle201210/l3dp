// Package integration exposes the printing plugin's verified WeChat Pay and SF protocol contract.
// Its private protocol component owns HTTP, encoding and cryptography; callers own authorization, persistence and retries.
package integration

import (
	"context"
	"net/http"

	"lina-plugin-l3dp/backend/internal/service/integration/internal/protocol"
)

// Config defines deployment configuration.
type Config = protocol.Config

// WechatConfig defines WeChat application and merchant configuration.
type WechatConfig = protocol.WechatConfig

// SFConfig defines SF partner configuration.
type SFConfig = protocol.SFConfig

// Identity defines verified app identity.
type Identity = protocol.Identity

// QRCode defines actual official Mini Program code image.
type QRCode = protocol.QRCode

// PaymentRequest defines persisted merchant payment request.
type PaymentRequest = protocol.PaymentRequest

// PaymentCreated defines verified prepay reference and client parameters.
type PaymentCreated = protocol.PaymentCreated

// PaymentResult defines verified payment facts.
type PaymentResult = protocol.PaymentResult

// RefundRequest defines full original-amount refund request.
type RefundRequest = protocol.RefundRequest

// RefundResult defines verified original-payment refund facts.
type RefundResult = protocol.RefundResult

// ShipmentRequest defines platform-owned contacts and actual parcel declaration.
type ShipmentRequest = protocol.ShipmentRequest

// ShipmentResult defines confirmed provider shipment facts.
type ShipmentResult = protocol.ShipmentResult

// ShipmentEvent defines actual courier route event.
type ShipmentEvent = protocol.ShipmentEvent

// Service performs one bounded remote operation; callers own persisted retries and local transactional state.
type Service interface {
	// WechatIdentity verifies a short-lived login code with code2session; it does not mint host tokens or create users.
	WechatIdentity(context.Context, string) (Identity, error)
	// CreateShopQRCode requests the official unlimited Mini Program code with scene=s=shopCode; missing app credentials or provider errors fail closed.
	CreateShopQRCode(context.Context, string) (QRCode, error)
	// CreatePayment signs an ordinary-merchant JSAPI v3 transaction and verifies the provider response before returning client parameters.
	CreatePayment(context.Context, PaymentRequest) (PaymentCreated, error)
	// QueryPayment authenticates a merchant-number lookup and verifies app/merchant identity, amount and provider state.
	QueryPayment(context.Context, string) (PaymentResult, error)
	// ClosePayment closes an unpaid provider transaction; errors or unknown states never imply closure.
	ClosePayment(context.Context, string) error
	// Refund submits one full-amount refund using an immutable refund number and verifies the response.
	Refund(context.Context, RefundRequest) (RefundResult, error)
	// QueryRefund queries the existing merchant refund number instead of resubmitting it.
	QueryRefund(context.Context, string) (RefundResult, error)
	// CreateShipment invokes SF standard order creation with platform request signing and explicit courier pickup.
	CreateShipment(context.Context, ShipmentRequest) (ShipmentResult, error)
	// QueryShipment queries the merchant order result and actual routing by the same stable merchant number.
	QueryShipment(context.Context, string) (ShipmentResult, error)
	// CancelShipment requests official cancellation and returns success only after provider acceptance.
	CancelShipment(context.Context, string) (ShipmentResult, error)
	// VerifyPayment validates signed headers, decrypts AES-GCM resource and verifies the configured app/merchant.
	VerifyPayment(context.Context, http.Header, []byte) (PaymentResult, error)
	// VerifyRefund validates signed headers and decrypts the official refund resource.
	VerifyRefund(context.Context, http.Header, []byte) (RefundResult, error)
	// VerifyShipment rejects unverified SF pushes: public RoutePushService has no universally specified signature contract.
	VerifyShipment(context.Context, http.Header, []byte) (ShipmentResult, error)
}

// serviceImpl binds the private protocol client to the stable business-facing service without duplicating protocol state.
type serviceImpl struct {
	*protocol.Client
}

var _ Service = (*serviceImpl)(nil)

// New creates the startup-owned protocol client with explicit HTTP injection; missing credentials fail closed when used.
func New(config Config, client *http.Client) (Service, error) {
	provider, err := protocol.New(config, client)
	if err != nil {
		return nil, err
	}
	return &serviceImpl{Client: provider}, nil
}
