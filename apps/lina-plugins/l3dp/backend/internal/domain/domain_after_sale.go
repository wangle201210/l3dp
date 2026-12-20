// This file defines the signed-delivery claim window and the operator-approved reprint workflow.

package domain

import "time"

// AfterSaleWindow limits submission, never approval or fulfillment.
const AfterSaleWindow = 72 * time.Hour

// AfterSaleType is the remedy requested for damaged printed pieces.
type AfterSaleType string

// AfterSaleState is independent of commercial order and conversation states.
type AfterSaleState string

// Remedy and lifecycle values match the after-sale dictionaries.
const (
	AfterSaleReprint  AfterSaleType  = "reprint"
	AfterSalePending  AfterSaleState = "pending"
	AfterSaleApproved AfterSaleState = "approved"
	AfterSaleReady    AfterSaleState = "ready"
	AfterSaleDone     AfterSaleState = "done"
	AfterSaleStopped  AfterSaleState = "stopped"
	AfterSaleRejected AfterSaleState = "rejected"
)

// AfterSaleDeadline derives eligibility solely from the first carrier-confirmed receipt.
func AfterSaleDeadline(status string, delivery *time.Time) time.Time {
	if delivery == nil || (Status(status) != Shipped && Status(status) != Completed) {
		return time.Time{}
	}
	return delivery.Add(AfterSaleWindow)
}

// ActiveClaims are the ticket states that block another claim and merchant settlement.
func ActiveClaims() []AfterSaleState {
	return []AfterSaleState{AfterSalePending, AfterSaleApproved, AfterSaleReady}
}
