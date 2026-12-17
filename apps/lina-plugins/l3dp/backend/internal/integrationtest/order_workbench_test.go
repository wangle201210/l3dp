// This file proves scoped order filters, immutable batch summaries and bounded exports against rollback-only PostgreSQL.

package integrationtest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
	"strconv"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// workbenchQuotes freezes server-selected process/name facts independently from mutable live materials.
type workbenchQuotes struct{ *transactionQuotes }

// integrationPayment is an already-authenticated provider projection for the real local payment owner.
func integrationPayment(number string, amount int64) integration.PaymentResult {
	return integration.PaymentResult{Number: number, AmountFen: amount, State: string(domain.Success), TransactionID: "gateway-" + number, PaidAt: time.Now().UTC()}
}

func (q workbenchQuotes) QuoteForOrder(ctx context.Context, in []modeling.QuoteItemInput, expedited bool, product domain.ShippingProduct) (modeling.Quotation, error) {
	out, err := q.transactionQuotes.QuoteForOrder(ctx, in, expedited, product)
	if err != nil {
		return out, err
	}
	for i := range out.Items {
		process, name := "fdm", "PLA-original"
		if out.Items[i].ModelID != in[0].ModelID {
			process, name = "sla", "Resin-original"
		}
		raw, err := json.Marshal(struct {
			Name        string `json:"name"`
			ProcessCode string `json:"processCode"`
		}{name, process})
		if err != nil {
			return modeling.Quotation{}, err
		}
		out.Items[i].MaterialSnapshot = raw
	}
	return out, nil
}

// exportAccess denies only the export privilege so unrelated read permissions cannot accidentally enable a download.
type exportAccess struct {
	transactionAccess
	allow bool
}

func (a exportAccess) Operator(ctx context.Context, key string) (string, error) {
	if key == "l3dp:orders:export" && !a.allow {
		return "", domain.Denied()
	}
	return a.transactionAccess.Operator(ctx, key)
}

// TestOrderWorkbenchFilters keeps all scopes and shortcut buckets aligned while summaries use original price/material/process facts.
func TestOrderWorkbenchFilters(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		orders, err := ordering.New(f.actor, workbenchQuotes{f.quotes}, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		first, err := orders.Place(f.ctx, f.selection("workbench-first"))
		requireNoError(t, err)
		paid, err := f.payments.Create(f.ctx, first.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		requireNoError(t, f.payments.ApplyPayment(f.ctx, integrationPayment(paid.Number, 2700)))
		second, err := orders.Place(f.ctx, f.selection("workbench-second"))
		requireNoError(t, err)
		boundary := time.Date(2026, 11, 15, 12, 0, 0, 123000000, time.UTC)
		// Business-time fixture only: no automatic created_at/updated_at maintenance is changed by production code.
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: first.ID}).Data(do.Order{CreatedAt: &boundary}).Update()
		requireNoError(t, err)
		later := boundary.Add(time.Millisecond)
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: second.ID}).Data(do.Order{CreatedAt: &later}).Update()
		requireNoError(t, err)
		// The line process snapshot must have been written from the server quote at Place time.
		assertRows(t, dao.OrderItem.Ctx(f.ctx).Where(do.OrderItem{OrderId: first.ID, ProcessCode: "fdm"}), 1)
		_, err = dao.Material.Ctx(f.ctx).WhereIn("id", f.materials).Data(do.Material{ProcessCode: "live-changed", Name: "renamed-live"}).Update()
		requireNoError(t, err)
		query := ordering.Query{Page: 1, PageSize: 1, CustomerID: f.actor.customer, CreatedFrom: boundary.UnixMilli(), CreatedTo: boundary.Add(time.Millisecond).UnixMilli(), ProcessCodes: []string{"sla"}}
		page, err := orders.List(f.ctx, query, ordering.Platform)
		requireNoError(t, err)
		if page.Total != 1 || page.FilteredTotal != 1 || len(page.Items) != 1 || page.Items[0].ID != first.ID {
			t.Fatalf("half-open millisecond/process filters failed: %+v", page)
		}
		row := page.Items[0]
		if row.CustomerUsername != "" {
			t.Fatal("missing host profile must leave the username unset")
		}
		if row.ItemCount != 2 || row.Quantity != 3 || row.EstimatedWeightG != "3.000000" || strings.Join(row.ProcessCodes, ",") != "fdm,sla" || strings.Join(row.MaterialNames, ",") != "PLA-original,Resin-original" {
			t.Fatalf("immutable production summary: %+v", row)
		}
		query.CreatedTo = 0
		query.Status = string(domain.PendingPayment)
		page, err = orders.List(f.ctx, query, ordering.Platform)
		requireNoError(t, err)
		if page.Total != 1 || page.FilteredTotal != 2 || len(page.Items) != 1 || page.Items[0].ID != second.ID {
			t.Fatalf("shortcuts must ignore only selected state: %+v", page)
		}
		for _, bucket := range page.StatusCounts {
			if (bucket.Status == string(domain.PendingReview) || bucket.Status == string(domain.PendingPayment)) && bucket.Count != 1 {
				t.Fatalf("wrong scoped status bucket: %+v", page.StatusCounts)
			}
		}
		query.ProcessCodes = []string{"live-changed"}
		page, err = orders.List(f.ctx, query, ordering.Platform)
		requireNoError(t, err)
		if page.Total != 0 || page.FilteredTotal != 0 {
			t.Fatal("live material process leaked into snapshot filtering")
		}
		other, err := ordering.New(f.other, workbenchQuotes{f.quotes}, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		page, err = other.List(f.ctx, ordering.Query{Page: 1, PageSize: 20, CustomerID: f.actor.customer}, ordering.Customer)
		requireNoError(t, err)
		if page.Total != 0 || page.FilteredTotal != 0 {
			t.Fatalf("status counts leaked another customer's orders: %+v", page)
		}
		wrongShop := f.actor
		wrongShop.shop += 100000
		merchant, err := ordering.New(wrongShop, workbenchQuotes{f.quotes}, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		page, err = merchant.List(f.ctx, ordering.Query{Page: 1, PageSize: 20, ShopID: f.actor.shop}, ordering.Merchant)
		requireNoError(t, err)
		if page.FilteredTotal != 0 || page.Total != 0 {
			t.Fatal("merchant-supplied filters widened its scope")
		}
		current, err := orders.Get(f.ctx, first.ID, ordering.Platform)
		requireNoError(t, err)
		requireNoError(t, orders.Review(f.ctx, first.ID, current.Order.Version, true, "workbench factory filter"))
		current, err = orders.Get(f.ctx, first.ID, ordering.Platform)
		requireNoError(t, err)
		requireNoError(t, orders.Assign(f.ctx, first.ID, current.Order.Version, f.factoryID, "assigned"))
		page, err = orders.List(f.ctx, ordering.Query{Page: 1, PageSize: 20, CustomerID: f.actor.customer, FactoryID: f.factoryID}, ordering.Platform)
		requireNoError(t, err)
		if page.Total != 1 || page.Items[0].ID != first.ID {
			t.Fatalf("factory filter ignored current assignment: %+v", page)
		}
		for _, bad := range []ordering.Query{{CreatedFrom: 10, CreatedTo: 10}, {CreatedFrom: -1}, {ProcessCodes: make([]string, 21)}, {Status: "arbitrary"}} {
			if _, err = orders.List(f.ctx, bad, ordering.Platform); !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("invalid filters accepted: %+v %v", bad, err)
			}
		}
	})
}

// TestOrderExportScopesAndSanitizes proves export-specific authorization, exact snapshots and safe spreadsheet text without private contacts.
func TestOrderExportScopesAndSanitizes(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		orders, err := ordering.New(f.actor, workbenchQuotes{f.quotes}, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		o, err := orders.Place(f.ctx, f.selection("export-row"))
		requireNoError(t, err)
		_, err = dao.Shop.Ctx(f.ctx).Where(do.Shop{Id: f.actor.shop}).Data(do.Shop{Name: "  =SUM(1,2)"}).Update()
		requireNoError(t, err)
		file, err := orders.Export(f.ctx, ordering.Query{CustomerID: f.actor.customer, ProcessCodes: []string{"fdm"}})
		requireNoError(t, err)
		if !strings.HasPrefix(file.ContentType, "text/csv") || !strings.HasSuffix(file.Filename, ".csv") {
			t.Fatalf("download metadata: %+v", file)
		}
		rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(file.Bytes), "\ufeff"))).ReadAll()
		requireNoError(t, err)
		if len(rows) != 2 || rows[1][0] != o.OrderNo || rows[1][2] != "'  =SUM(1,2)" || rows[1][10] != "25.00" || rows[1][12] != "2.00" || rows[1][13] != "27.00" {
			t.Fatalf("unsafe or imprecise CSV: %+v", rows)
		}
		if strings.Contains(string(file.Bytes), "13800000001") || strings.Contains(string(file.Bytes), "客户地址1号") {
			t.Fatal("export exposed private recipient contacts")
		}
		denied, err := ordering.New(exportAccess{transactionAccess: f.actor}, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		_, err = denied.Export(f.ctx, ordering.Query{})
		requireCode(t, err, domain.CodeDenied)
		file, err = orders.Export(f.ctx, ordering.Query{CustomerID: f.other.customer})
		requireNoError(t, err)
		rows, err = csv.NewReader(strings.NewReader(strings.TrimPrefix(string(file.Bytes), "\ufeff"))).ReadAll()
		requireNoError(t, err)
		if len(rows) != 1 {
			t.Fatal("export ignored customer filter")
		}
	})
}

// TestOrderExportHardLimit inserts cheap order metadata and rejects the 10001st matching row without truncation or item-by-item queries.
func TestOrderExportHardLimit(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		batch := make([]do.Order, 0, ordering.MaxExportOrders+1)
		for i := 0; i <= ordering.MaxExportOrders; i++ {
			number := f.code + "-" + strconv.Itoa(i)
			batch = append(batch, do.Order{OrderNo: number, CustomerId: f.actor.customer, ShopId: f.actor.shop, GoodsAmountFen: 1, TotalAmountFen: 1, ReceiverSnapshot: "{}", IdempotencyKey: number, RequestHash: strings.Repeat("a", 64)})
		}
		_, err := dao.Order.Ctx(f.ctx).Data(batch).Batch(500).Insert()
		requireNoError(t, err)
		_, err = f.orders.Export(f.ctx, ordering.Query{CustomerID: f.actor.customer})
		if !bizerr.Is(err, ordering.CodeExportLimit) {
			t.Fatalf("export did not reject 10001 rows explicitly: %+v", err)
		}
		var newest *entity.Order
		requireNoError(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}).OrderDesc("id").Scan(&newest))
		_, err = dao.Order.Ctx(f.ctx).Where(do.Order{Id: newest.Id}).Data(do.Order{OrderNo: fmt.Sprintf("OUTSIDE-%d", newest.Id)}).Update()
		requireNoError(t, err)
		file, err := f.orders.Export(f.ctx, ordering.Query{CustomerID: f.actor.customer, Keyword: f.code})
		requireNoError(t, err)
		rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(file.Bytes), "\ufeff"))).ReadAll()
		requireNoError(t, err)
		if len(rows) != ordering.MaxExportOrders+1 {
			t.Fatalf("exact export limit not respected: %d", len(rows))
		}
	})
}
