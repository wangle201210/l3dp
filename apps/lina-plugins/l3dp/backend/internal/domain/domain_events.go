// This file defines persisted event, actor and refund-reason values shared by transaction owners and official dictionaries.

package domain

// EventType is an order-domain action from the l3dp_order_event dictionary.
type EventType string

// Order events describe commercial facts independently of generic request logs.
const (
	EventExpectedShipment EventType = "expected_shipment"
	EventPaintingQuoted   EventType = "painting_quoted"
	EventCreated          EventType = "created"
	EventPaid             EventType = "paid"
	EventReviewApproved   EventType = "review_approved"
	EventReviewRejected   EventType = "review_rejected"
	EventCancelled        EventType = "cancelled"
	EventPaymentExpired   EventType = "payment_expired"
	EventRefundRequested  EventType = "refund_requested"
	EventRefunded         EventType = "refunded"
	EventRefundFailed     EventType = "refund_failed"
	EventRefundReconciled EventType = "refund_reconciled"
	EventRefundAttention  EventType = "refund_attention"
	EventAssigned         EventType = "assigned"
	EventPrinting         EventType = "printing"
	EventReady            EventType = "ready"
	EventShipped          EventType = "shipped"
	EventDelivered        EventType = "delivered"
	EventCompleted        EventType = "completed"
)

// ExternalRefundEventPrefix identifies only platform-side refund observations in the order timeline.
const ExternalRefundEventPrefix = "external-refund:"

// ActorType separates a customer's identity from an operator or verified system action.
type ActorType string

// Actor kinds correspond to the l3dp_actor_type dictionary and database ownership checks.
const (
	ActorCustomer ActorType = "customer"
	ActorOperator ActorType = "operator"
	ActorSystem   ActorType = "system"
)

// RefundReason is one of the two confirmed full-refund qualifications.
type RefundReason string

// Refund qualifications are mutually exclusive with an approved human review.
const (
	RefundBeforeReview   RefundReason = "before_review_cancel"
	RefundReviewRejected RefundReason = "review_rejected"
)

// Carrier identifies the one supported logistics provider in the shipment event source.
type Carrier string

// CarrierSF is the platform-integrated SF standard-service provider.
const CarrierSF Carrier = "sf"
