// Package domain defines stable business states and exact monetary rules for the printing plugin.
package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
)

// Status is a persisted business state, independent of translated dictionary labels.
type Status string

// Business states are shared by API validation, transactional services and tests.
const (
	Active            Status = "active"
	Disabled          Status = "disabled"
	PendingPainting   Status = "pending_painting"
	PendingPayment    Status = "pending_payment"
	PendingReview     Status = "pending_review"
	PendingProduction Status = "pending_production"
	Producing         Status = "producing"
	PendingShipment   Status = "pending_shipment"
	Shipped           Status = "shipped"
	Completed         Status = "completed"
	Cancelled         Status = "cancelled"
	Expired           Status = "expired"
	Refunding         Status = "refunding"
	Refunded          Status = "refunded"
	ReviewPending     Status = "pending"
	ReviewApproved    Status = "approved"
	ReviewRejected    Status = "rejected"
	Created           Status = "created"
	Waiting           Status = "waiting"
	Unknown           Status = "unknown"
	Success           Status = "success"
	Closed            Status = "closed"
	Failed            Status = "failed"
	Processing        Status = "processing"
	Ready             Status = "ready"
	Ordered           Status = "ordered"
	PickedUp          Status = "picked_up"
	ReprintException  Status = "exception"
	Delivered         Status = "delivered"
	Generated         Status = "generated"
	Confirmed         Status = "confirmed"
	Paid              Status = "paid"
)

// PaymentWindow is measured from order creation or the confirmed painting quote, independently of payment attempts.
const PaymentWindow = 3 * 24 * time.Hour

// PaymentDeadline caps outstanding orders at the current window without extending an earlier cutoff.
func PaymentDeadline(created, quoted, deadline *time.Time) time.Time {
	if quoted != nil {
		created = quoted
	}
	if created == nil {
		return time.Time{}
	}
	limit := created.Add(PaymentWindow)
	if deadline != nil && deadline.Before(limit) {
		return *deadline
	}
	return limit
}

// AddressDigest identifies exactly the recipient shown at checkout. PostgreSQL text fields exclude NUL.
func AddressDigest(name, phone, province, city, district, address string) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{name, phone, province, city, district, address}, "\x00")))
	return hex.EncodeToString(digest[:])
}

// ValidSFAddress checks the same UTF-8 byte limits at data entry, checkout and carrier submission.
// District is optional. Names and administrative divisions must also fit their database columns.
func ValidSFAddress(name, phone, province, city, district, address string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 100 && utf8.RuneCountInString(name) <= 64 &&
		strings.TrimSpace(phone) != "" && len(phone) <= 20 &&
		strings.TrimSpace(province) != "" && utf8.RuneCountInString(province) <= 64 &&
		strings.TrimSpace(city) != "" && utf8.RuneCountInString(city) <= 64 &&
		utf8.RuneCountInString(district) <= 64 &&
		strings.TrimSpace(address) != "" && len(address) <= 200
}

// Milli projects database timestamps to the host API's Unix millisecond contract.
func Milli(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.UnixMilli()
}

// RoundFen rounds a nonnegative exact rational to integer fen without float conversion.
func RoundFen(value *big.Rat) (int64, error) {
	if value == nil || value.Sign() < 0 {
		return 0, Invalid()
	}
	n := new(big.Int).Mul(value.Num(), big.NewInt(2))
	n.Add(n, value.Denom())
	n.Quo(n, new(big.Int).Mul(value.Denom(), big.NewInt(2)))
	if !n.IsInt64() {
		return 0, Invalid()
	}
	return n.Int64(), nil
}

// Commission computes the confirmed product-paid basis at the immutable order rate.
func Commission(goods int64, bps int) (int64, error) {
	if goods < 0 || bps < 0 || bps > 10000 {
		return 0, Invalid()
	}
	n := new(big.Int).Mul(big.NewInt(goods), big.NewInt(int64(bps)))
	return RoundFen(new(big.Rat).SetFrac(n, big.NewInt(10000)))
}

// PositiveDecimal parses a bounded positive decimal used for weight and gram prices.
func PositiveDecimal(value string) (*big.Rat, error) {
	if len(value) == 0 || len(value) > 40 {
		return nil, Invalid()
	}
	for _, r := range value {
		if (r < '0' || r > '9') && r != '.' {
			return nil, Invalid()
		}
	}
	n, ok := new(big.Rat).SetString(value)
	if !ok || n.Sign() <= 0 {
		return nil, Invalid()
	}
	return n, nil
}

// ShippingProduct uses the l3dp_sf_product dictionary codes shared by checkout and SF booking.
type ShippingProduct string

const (
	SFStandard ShippingProduct = "2"
	SFExpress  ShippingProduct = "1"
)
