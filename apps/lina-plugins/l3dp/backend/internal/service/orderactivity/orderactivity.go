// Package orderactivity owns the independent customer-activity counter shared by order, payment and support transactions.
package orderactivity

import "context"

// Service records only successfully committed customer business facts. Callers own authorization,
// replay qualification and the existing business transaction; no operation changes commercial versions.
type Service interface {
	// Record increments an existing order inside the caller's transaction. Missing orders,
	// invalid IDs and a missing transaction fail closed, so activity cannot survive business rollback.
	Record(ctx context.Context, orderID int64) error
}

// serviceImpl has no process-local state or separate connection; generated DAOs reuse the transaction context.
type serviceImpl struct{}

var _ Service = (*serviceImpl)(nil)

// New constructs the stateless counter owner once for injection into business owners.
func New() Service { return &serviceImpl{} }
