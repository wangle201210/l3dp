// This file verifies real order placement and real model quotation share the 500 MiB distinct-source quota.
// Only byte-size metadata is enlarged; no fixture allocates a large file or replaces server quotation with client fields.

package integrationtest

import (
	"context"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"strconv"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// Quotation uses only persisted metrics. New orders may check metadata but never download sources.
type quotaReadFiles struct{ filecap.Service }
type quotaReadStorage struct {
	storagecap.Service
	size int64
}

func (s quotaReadStorage) BatchStat(_ context.Context, in storagecap.BatchStatInput) (*storagecap.BatchStatOutput, error) {
	out := &storagecap.BatchStatOutput{}
	for _, path := range in.Paths {
		out.Objects = append(out.Objects, &storagecap.Object{Path: path, Size: s.size})
	}
	return out, nil
}

// TestOrderDistinctSourceQuota proves one-byte-over rejection, exact-boundary placement, print-quantity independence and ownership.
func TestOrderDistinctSourceQuota(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{size: modeling.MaxUploadBytes}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		metrics := `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`
		// Five distinct 100 MiB snapshots reach the order ceiling; a sixth one-byte source must fail.
		now := time.Now().UTC()
		modelIDs := append([]int64(nil), f.models...)
		for len(modelIDs) < 6 {
			i := len(modelIDs)
			id, err := dao.Model.Ctx(f.ctx).Data(do.Model{
				CustomerId: f.actor.customer, SourceFileId: f.code + "-quota-" + strconv.Itoa(i),
				SizeBytes: modeling.MaxUploadBytes, Sha256: strings.Repeat(strconv.Itoa(i+1), 64),
				Extension: "stl", ArchiveStoragePath: "quota/" + f.code + "/" + strconv.Itoa(i), ArchivedAt: &now,
				ParseStatus: domain.Ready, BaseMetrics: metrics,
			}).InsertAndGetId()
			requireNoError(t, err)
			modelIDs = append(modelIDs, id)
		}
		for _, id := range modelIDs {
			_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: id}).Data(do.Model{SizeBytes: modeling.MaxUploadBytes, BaseMetrics: metrics}).Update()
			requireNoError(t, err)
		}
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: modelIDs[5]}).Data(do.Model{SizeBytes: 1}).Update()
		requireNoError(t, err)
		lines := make([]ordering.ConfirmedItem, 0, len(modelIDs))
		for _, id := range modelIDs {
			lines = append(lines, ordering.ConfirmedItem{ModelID: id, MaterialID: f.materials[0], Quantity: 1, UnitAmountFen: 1000, GoodsAmountFen: 1000})
		}
		input := ordering.PlaceInput{Items: lines, AddressID: f.addressID, AddressDigest: f.addressDigest, GoodsAmountFen: 6000, TotalAmountFen: 6000, IdempotencyKey: "source-quota-over"}
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeInvalid)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		input.Items = input.Items[:5]
		input.GoodsAmountFen, input.TotalAmountFen = 5000, 5000
		input.IdempotencyKey = "source-quota-exact"
		selections := make([]modeling.QuoteItemInput, 0, len(input.Items))
		for _, line := range input.Items {
			selections = append(selections, modeling.QuoteItemInput{ModelID: line.ModelID, MaterialID: line.MaterialID, Quantity: line.Quantity})
		}
		quote, err := models.Quote(f.ctx, selections, false, "")
		requireNoError(t, err)
		input.QuoteDigest = quote.QuoteDigest
		missing, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		blocked, err := ordering.New(f.actor, missing, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		_, err = blocked.Place(f.ctx, input)
		requireCode(t, err, domain.CodeModelSourceMissing)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		exact, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		replay, err := blocked.Place(f.ctx, input)
		requireNoError(t, err)
		if replay.ID != exact.ID {
			t.Fatal("archive check changed an existing order")
		}
		if exact.Status != string(domain.PendingPayment) || exact.TotalAmountFen != 5000 {
			t.Fatalf("five 100 MiB sources did not place exactly at 500 MiB: %+v", exact)
		}
		// A historical size above the new per-file ceiling remains stored, but cannot enter a new quotation/order.
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: modelIDs[0]}).Data(do.Model{SizeBytes: modeling.MaxUploadBytes + 1}).Update()
		requireNoError(t, err)
		input.Items = input.Items[:1]
		input.GoodsAmountFen, input.TotalAmountFen = 1000, 1000
		input.IdempotencyKey = "oversized-single-source"
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeInvalid)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 1)
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: modelIDs[0]}).Data(do.Model{SizeBytes: modeling.MaxUploadBytes}).Update()
		requireNoError(t, err)
		// A duplicated pair cannot bypass the line quantity limit. A distinct material may reuse the original.
		repeated := ordering.PlaceInput{Items: []ordering.ConfirmedItem{{ModelID: modelIDs[0], MaterialID: f.materials[0], Quantity: 10000, UnitAmountFen: 1000, GoodsAmountFen: 10000000}, {ModelID: modelIDs[0], MaterialID: f.materials[0], Quantity: 10000, UnitAmountFen: 1000, GoodsAmountFen: 10000000}}, AddressID: f.addressID, AddressDigest: f.addressDigest, GoodsAmountFen: 20000000, TotalAmountFen: 20000000, IdempotencyKey: "repeated-source"}
		_, err = orders.Place(f.ctx, repeated)
		requireCode(t, err, domain.CodeInvalid)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 1)
		repeated.Items[1].MaterialID = f.materials[1]
		quote, err = models.Quote(f.ctx, []modeling.QuoteItemInput{
			{ModelID: modelIDs[0], MaterialID: f.materials[0], Quantity: 10000},
			{ModelID: modelIDs[0], MaterialID: f.materials[1], Quantity: 10000},
		}, false, "")
		requireNoError(t, err)
		repeated.QuoteDigest = quote.QuoteDigest
		_, err = orders.Place(f.ctx, repeated)
		requireNoError(t, err)
		otherModels, err := modeling.New(f.other, quotaReadFiles{}, quotaReadStorage{}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		otherOrders, err := ordering.New(f.other, otherModels, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		repeated.AddressID = f.otherAddressID
		repeated.AddressDigest = f.otherAddressDigest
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
