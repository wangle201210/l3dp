// This file verifies real order placement and real model quotation share the 500 MiB distinct-source quota.
// Only byte-size metadata is enlarged; no fixture allocates a large file or replaces server quotation with client fields.

package integrationtest

import (
	"testing"

	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// quotaReadFiles and quotaReadStorage satisfy explicit construction; quotation must use persisted snapshots without any owner I/O.
type quotaReadFiles struct{ filecap.Service }
type quotaReadStorage struct{ storagecap.Service }

// TestOrderDistinctSourceQuota proves one-byte-over rejection, exact-boundary placement, print-quantity independence and ownership.
func TestOrderDistinctSourceQuota(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, ordering.Config{})
		requireNoError(t, err)
		metrics := `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`
		for i, size := range []int64{modeling.MaxSourceBytes / 2, modeling.MaxSourceBytes/2 + 1} {
			_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[i]}).Data(do.Model{SizeBytes: size, BaseMetrics: metrics}).Update()
			requireNoError(t, err)
		}
		input := ordering.PlaceInput{Items: []ordering.ConfirmedItem{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 1, UnitAmountFen: 1000, GoodsAmountFen: 1000}, {ModelID: f.models[1], MaterialID: f.materials[1], Quantity: 1, UnitAmountFen: 1000, GoodsAmountFen: 1000}}, AddressID: f.addressID, GoodsAmountFen: 2000, TotalAmountFen: 2000, IdempotencyKey: "source-quota"}
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeInvalid)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[1]}).Data(do.Model{SizeBytes: modeling.MaxSourceBytes / 2}).Update()
		requireNoError(t, err)
		exact, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		if exact.Status != string(domain.PendingPayment) || exact.TotalAmountFen != 2000 {
			t.Fatalf("exact 500 MiB order was not placed: %+v", exact)
		}
		// One source selected twice for many copies consumes its original bytes only once.
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[0]}).Data(do.Model{SizeBytes: modeling.MaxSourceBytes}).Update()
		requireNoError(t, err)
		repeated := ordering.PlaceInput{Items: []ordering.ConfirmedItem{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 10000, UnitAmountFen: 1000, GoodsAmountFen: 10000000}, {ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 10000, UnitAmountFen: 1000, GoodsAmountFen: 10000000}}, AddressID: f.addressID, GoodsAmountFen: 20000000, TotalAmountFen: 20000000, IdempotencyKey: "repeated-source"}
		_, err = orders.Place(f.ctx, repeated)
		requireNoError(t, err)
		otherModels, err := modeling.New(f.other, quotaReadFiles{}, quotaReadStorage{}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		otherOrders, err := ordering.New(f.other, otherModels, ordering.Config{})
		requireNoError(t, err)
		repeated.AddressID = f.otherAddressID
		repeated.IdempotencyKey = "foreign-source"
		_, err = otherOrders.Place(f.ctx, repeated)
		requireCode(t, err, domain.CodeNotFound)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.other.customer}), 0)
	})
}

// TestOrderChecksServerQuotationQuota keeps the ordering boundary safe even if a pricing implementation returns excessive source bytes.
func TestOrderChecksServerQuotationQuota(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		f.quotes.sourceSizes[f.models[0]] = modeling.MaxSourceBytes
		f.quotes.sourceSizes[f.models[1]] = 1
		_, err := f.orders.Place(f.ctx, f.selection("server-quote-guard"))
		requireCode(t, err, domain.CodeInvalid)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
	})
}
