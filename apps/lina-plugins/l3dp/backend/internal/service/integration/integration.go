// Package integration exposes the printing plugin's Sanrun payment, OAuth identity and SF protocol contract.
// Its private protocol component owns HTTP, encoding and cryptography; callers own authorization, persistence and retries.
package integration

import (
	"context"
	"encoding/json"
	"lina-core/pkg/plugin/capability/cachecap"
	"lina-core/pkg/plugin/capability/lockcap"
	"net/http"

	"lina-plugin-l3dp/backend/internal/service/integration/internal/protocol"
)

// Config defines deployment configuration.
type Config = protocol.Config

// WechatConfig defines official-account OAuth and messaging settings.
type WechatConfig = protocol.WechatConfig

// WechatAddressConfig contains only the public JS-SDK configuration for choosing an address.
type WechatAddressConfig = protocol.WechatAddressConfig

// WechatTemplate describes a configured business notification without sample data.
type WechatTemplate = protocol.WechatTemplate

// WechatTemplateMessage binds one authorized subscriber to a stable delivery ID.
type WechatTemplateMessage = protocol.WechatTemplateMessage

// SanrunConfig defines the payment gateway authentication and fixed callback targets.
type SanrunConfig = protocol.SanrunConfig

// SFConfig defines SF partner configuration.
type SFConfig = protocol.SFConfig

// Identity defines verified app identity.
type Identity = protocol.Identity

// PaymentChannel defines the supported official trade scenarios.
type PaymentChannel = protocol.PaymentChannel

const (
	ChannelJSAPI    PaymentChannel = protocol.ChannelJSAPI
	ChannelWXNative PaymentChannel = protocol.ChannelWXNative
	ChannelAliWap   PaymentChannel = protocol.ChannelAliWap
)

// PaymentRequest carries the prepared request and ledger facts for a single submission. Never log or persist it.
type PaymentRequest = protocol.PaymentRequest

// JSAPICredential contains only the six signed fields accepted by WeChat.
type JSAPICredential = protocol.JSAPICredential

// PaymentCreated defines verified gateway reference, safe client URLs and initial financial state.
type PaymentCreated = protocol.PaymentCreated

// PaymentResult defines verified payment facts.
type PaymentResult = protocol.PaymentResult

// RefundRequest defines full original-amount refund request.
type RefundRequest = protocol.RefundRequest

// RefundResult defines verified original-payment refund facts.
type RefundResult = protocol.RefundResult

// ShipmentRequest defines platform-owned contacts and actual parcel declaration.
type ShipmentRequest = protocol.ShipmentRequest

// ValidateSFParcel checks the same package constraints used by the SF wire encoder before reservation.
func ValidateSFParcel(data json.RawMessage) error {
	return protocol.ValidateSFParcel(data)
}

// SameSFParcel compares the effective SF declarations before reusing an existing reservation.
func SameSFParcel(frozen, submitted json.RawMessage) bool {
	return protocol.SameSFParcel(frozen, submitted)
}

// ShipmentResult defines confirmed provider shipment facts.
type ShipmentResult = protocol.ShipmentResult

// ShipmentEvent defines actual courier route event.
type ShipmentEvent = protocol.ShipmentEvent

// WaybillDocument contains verified PDF bytes and opaque SF metadata; callers own shipment authorization and persistence.
type WaybillDocument = protocol.WaybillDocument

// ValidWaybillPDF applies the callback's PDF checks to private copies and replays.
func ValidWaybillPDF(data []byte) bool {
	return protocol.ValidWaybillPDF(data)
}

const (
	// MaxWaybillBytes bounds one decoded SF cloud-print PDF.
	MaxWaybillBytes = protocol.MaxWaybillBytes
	// MaxWaybillCallbackBytes bounds the raw URL-encoded cloud-print callback body before parsing.
	MaxWaybillCallbackBytes = protocol.MaxWaybillCallbackBytes
)

// Service performs one bounded remote operation; callers own persisted retries and local transactional state.
type Service interface {
	// JSAPIAppID returns the public OAuth identifier, or empty when new JSAPI payments are disabled.
	JSAPIAppID() string
	// WechatProfile verifies a userinfo grant and returns only verified identity and public display fields.
	WechatProfile(context.Context, string) (Identity, error)
	// WechatOAuthIdentity exchanges one official-account OAuth code without returning provider credentials.
	WechatOAuthIdentity(context.Context, string) (Identity, error)
	// WechatAddressSignature signs the exact fragment-free H5 URL validated by the caller.
	WechatAddressSignature(context.Context, string) (WechatAddressConfig, error)
	// WechatTemplates lists account business templates for authorized configuration only.
	// Missing credentials, permission errors and malformed replies are not empty lists.
	WechatTemplates(context.Context) ([]WechatTemplate, error)
	// SendWechatTemplate submits one consented employee notification, with a caller-stable client ID.
	// Only (0,nil) means accepted, not delivered. A nonzero code is a provider rejection;
	// an error without a code can mean the outcome is unknown. Never log the input.
	SendWechatTemplate(context.Context, WechatTemplateMessage) (int, error)
	// PreparePayment validates configuration and returns a request authenticated for this client.
	// On failure callers must not reserve a number. Fill in ledger facts and submit once via CreatePayment.
	PreparePayment(context.Context) (PaymentRequest, error)
	// CreatePayment signs an ordinary-merchant WX_NATIVE, WX_JSAPI or ALI_WAP transaction and verifies the response before returning invocation data.
	CreatePayment(context.Context, PaymentRequest) (PaymentCreated, error)
	// QueryPayment authenticates a merchant-number lookup and verifies app/merchant identity, amount and provider state; NotFound is reserved for the canonical scoped provider absence response.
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
	// A route error may accompany a verified order and mother waybill. Preserve that identity only, and stop dispatch or cancellation.
	// A CancellationCheck hint accompanying an order-query error permits checking an authorized cancellation by original number only.
	QueryShipment(context.Context, string) (ShipmentResult, error)
	// CancelShipment requests official cancellation and returns success only after provider acceptance.
	CancelShipment(context.Context, string) (ShipmentResult, error)
	// VerifyPayment validates all nonempty string fields including unknown fields with HMAC and verifies orderType/app/merchant.
	VerifyPayment(context.Context, http.Header, []byte) (PaymentResult, error)
	// VerifyRefund validates the refund HMAC projection, retaining its gateway PaymentID for ledger correlation.
	VerifyRefund(context.Context, http.Header, []byte) (RefundResult, error)
	// VerifyShipment rejects unverified SF pushes: public RoutePushService has no universally specified signature contract.
	VerifyShipment(context.Context, http.Header, []byte) (ShipmentResult, error)
	// VerifyWaybill verifies the configured SF checkword digest and bounded PDF, rejecting malformed input without exposing it.
	// The caller must authorize the signed waybill, persist idempotently and acknowledge only after persistence succeeds.
	VerifyWaybill(context.Context, http.Header, []byte) (WaybillDocument, error)
}

// serviceImpl binds the private protocol client to the stable business-facing service without duplicating protocol state.
type serviceImpl struct {
	*protocol.Client
}

var _ Service = (*serviceImpl)(nil)

// New creates the startup-owned protocol client with explicit HTTP injection; missing credentials fail closed when used.
func New(config Config, client *http.Client, cache cachecap.Service, lock lockcap.Service) (Service, error) {
	provider, err := protocol.New(config, client, cache, lock)
	if err != nil {
		return nil, err
	}
	return &serviceImpl{Client: provider}, nil
}
