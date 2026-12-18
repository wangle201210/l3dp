// This file owns rollback-only PostgreSQL fixtures and explicit host/protocol substitutes for transaction integration tests.
// Only quoting and verified external results are substituted; every commercial write uses the real service and generated DAO.

package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	"lina-plugin-l3dp/backend/internal/service/painting"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/finance"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// transactionAccess selects genuine fixture identities; this test does not replace the production service's ownership filters.
type transactionAccess struct {
	customer int64
	shop     int64
	user     string
}

func (a transactionAccess) RegisteredCustomer(context.Context) (int64, error) { return a.customer, nil }
func (a transactionAccess) Customer(context.Context) (int64, error)           { return a.customer, nil }
func (a transactionAccess) Shop(context.Context) (int64, error)               { return a.shop, nil }
func (a transactionAccess) User(context.Context) (string, error)              { return a.user, nil }
func (a transactionAccess) HasShopIdentity(context.Context) (bool, error)     { return a.shop > 0, nil }
func (a transactionAccess) Operator(context.Context, string) (string, error) {
	return a.user, nil
}

// transactionQuotes returns deterministic exact prices only for the models/materials inserted by the current fixture.
type transactionQuotes struct {
	modeling.Service
	materials   map[int64]int64
	prices      map[int64]int64
	sourceSizes map[int64]int64
}

func (q *transactionQuotes) QuoteForOrder(_ context.Context, input []modeling.QuoteItemInput, _ bool, _ domain.ShippingProduct) (modeling.Quotation, error) {
	result := modeling.Quotation{QuoteDigest: strings.Repeat("a", 64), Items: make([]modeling.QuoteItem, 0, len(input))}
	seen := make(map[int64]bool, len(input))
	for _, item := range input {
		if q.materials[item.ModelID] != item.MaterialID || item.Quantity <= 0 {
			return modeling.Quotation{}, domain.Invalid()
		}
		unit := q.prices[item.ModelID]
		line := modeling.QuoteItem{ModelID: item.ModelID, MaterialID: item.MaterialID, Quantity: item.Quantity, EstimatedWeightG: "1.000000", UnitAmountFen: unit, GoodsAmountFen: unit * int64(item.Quantity), MaterialSnapshot: json.RawMessage(`{"name":"fixture-material","densityGCm3":"1"}`), PrintSpec: json.RawMessage(`{"volumeCm3":"1","lengthMm":"10","widthMm":"10","heightMm":"10"}`), PricingSnapshot: json.RawMessage(`{"rounding":"half-up","weightFactor":"1"}`)}
		result.Items = append(result.Items, line)
		result.GoodsAmountFen += line.GoodsAmountFen
		if !seen[item.ModelID] {
			result.SourceSizeBytes += q.sourceSizes[item.ModelID]
			seen[item.ModelID] = true
		}
	}
	result.ShippingAmountFen = 200
	result.TotalAmountFen = result.GoodsAmountFen + 200
	result.PricingSnapshot = json.RawMessage(`{"policyVersion":0,"shippingAmountFen":200}`)
	return result, nil
}

// readyGateway supplies a configured, already authenticated app to payment-only test doubles.
type readyGateway struct{ integration.Service }

func (r readyGateway) JSAPI() integration.Service { return r }
func (readyGateway) JSAPIAppID() string           { return "" }

func (readyGateway) PreparePayment(context.Context) (integration.PaymentRequest, error) {
	return integration.PaymentRequest{}, nil
}

// transactionRemote replaces already-authenticated provider results, never the local persistence or lifecycle.
type transactionRemote struct {
	readyGateway
	payments  []integration.PaymentRequest
	shipments []integration.ShipmentRequest
}

func (r *transactionRemote) CreatePayment(_ context.Context, input integration.PaymentRequest) (integration.PaymentCreated, error) {
	r.payments = append(r.payments, input)
	return integration.PaymentCreated{PrepayID: "gateway-" + input.Number, CodeURL: "weixin://wxpay/bizpayurl?pr=fixture", Result: &integration.PaymentResult{Number: input.Number, State: string(domain.Waiting), TransactionID: "gateway-" + input.Number, AmountFen: input.AmountFen}}, nil
}

func (r *transactionRemote) CreateShipment(_ context.Context, input integration.ShipmentRequest) (integration.ShipmentResult, error) {
	r.shipments = append(r.shipments, input)
	return integration.ShipmentResult{Number: input.Number, CarrierOrderNo: input.Number, TrackingNo: "SF-" + input.Number, State: string(domain.Ordered)}, nil
}

// transactionFixture retains only current-test identities and shared service instances.
type transactionFixture struct {
	ctx                context.Context
	code               string
	actor              transactionAccess
	other              transactionAccess
	quotes             *transactionQuotes
	remote             *transactionRemote
	orders             ordering.Service
	payments           payservice.Service
	logistics          logistics.Service
	finance            finance.Service
	addressID          int64
	otherAddressID     int64
	addressDigest      string
	otherAddressDigest string
	factoryID          int64
	models             []int64
	materials          []int64
}

// withTransaction isolates configuration and guarantees rollback even when a nested test uses t.Fatal/Goexit.
func withTransaction(t *testing.T, run func(*testing.T, *transactionFixture)) {
	t.Helper()
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	code, err := domain.Number("T")
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback current commercial test fixture")
	err = dao.Shop.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		t.Run("rollback-only", func(t *testing.T) {
			fixture := newTransactionFixture(t, ctx, code)
			run(t, fixture)
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	remaining, err := dao.Shop.Ctx(t.Context()).Where(do.Shop{Code: code}).Count()
	if err != nil || remaining != 0 {
		t.Fatalf("fixture did not roll back: remaining=%d err=%v", remaining, err)
	}
}

// newTransactionFixture inserts real referents for every quoted line and payment archival prerequisite.
func newTransactionFixture(t *testing.T, ctx context.Context, code string) *transactionFixture {
	t.Helper()
	f := &transactionFixture{ctx: ctx, code: code, quotes: &transactionQuotes{materials: make(map[int64]int64), prices: make(map[int64]int64), sourceSizes: make(map[int64]int64)}, remote: &transactionRemote{}}
	var err error
	f.actor.shop, err = dao.Shop.Ctx(ctx).Data(do.Shop{Code: code, Name: "交易测试商户", CommissionRateBps: 1000, PayeeSnapshot: `{"account":"test-only"}`}).InsertAndGetId()
	requireNoError(t, err)
	bound := time.Now().UTC()
	userAnchor, err := strconv.ParseInt(code[len(code)-7:], 16, 32)
	requireNoError(t, err)
	f.actor.user = strconv.FormatInt(1000000000+userAnchor, 10)
	f.actor.customer, err = dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: f.actor.user, ShopId: f.actor.shop, BoundAt: &bound}).InsertAndGetId()
	requireNoError(t, err)
	f.other.user = strconv.FormatInt(1000000001+userAnchor, 10)
	f.other.customer, err = dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: f.other.user}).InsertAndGetId()
	requireNoError(t, err)
	f.addressDigest = domain.AddressDigest("owner", "13800000001", "广东省", "深圳市", "南山区", "客户地址1号")
	f.otherAddressDigest = domain.AddressDigest("other", "13800000002", "广东省", "深圳市", "福田区", "其他客户地址")
	f.addressID, err = dao.Address.Ctx(ctx).Data(do.Address{CustomerId: f.actor.customer, ReceiverName: "owner", ReceiverPhone: "13800000001", Province: "广东省", City: "深圳市", District: "南山区", Address: "客户地址1号"}).InsertAndGetId()
	requireNoError(t, err)
	f.otherAddressID, err = dao.Address.Ctx(ctx).Data(do.Address{CustomerId: f.other.customer, ReceiverName: "other", ReceiverPhone: "13800000002", Province: "广东省", City: "深圳市", District: "福田区", Address: "其他客户地址"}).InsertAndGetId()
	requireNoError(t, err)
	f.factoryID, err = dao.Factory.Ctx(ctx).Data(do.Factory{Code: code, Name: "交易测试工厂", ContactName: "factory", ContactPhone: "13900000001", Province: "广东省", City: "深圳市", District: "宝安区", Address: "工厂地址2号"}).InsertAndGetId()
	requireNoError(t, err)
	for i := range 2 {
		material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: code + strconv.Itoa(i), Name: "fixture-material", DensityGCm3: "1", PricePerGramFen: "1000", PricingParams: `{}`}).InsertAndGetId()
		requireNoError(t, err)
		model, err := dao.Model.Ctx(ctx).Data(do.Model{CustomerId: f.actor.customer, SourceFileId: code + strconv.Itoa(i), SizeBytes: 1024, Sha256: strings.Repeat(strconv.Itoa(i+1), 64), Extension: "stl", ArchiveStoragePath: "fixture/" + code + "/" + strconv.Itoa(i), ArchivedAt: &bound, ParseStatus: domain.Ready, BaseMetrics: `{"volumeCm3":"1","lengthMm":"10","widthMm":"10","heightMm":"10"}`}).InsertAndGetId()
		requireNoError(t, err)
		f.models = append(f.models, model)
		f.materials = append(f.materials, material)
		f.quotes.materials[model] = material
		f.quotes.prices[model] = 1000 - int64(i)*500
		f.quotes.sourceSizes[model] = 1024
	}
	f.payments, err = payservice.New(f.actor, f.remote, orderactivity.New(), payservice.Config{})
	requireNoError(t, err)
	f.orders, err = ordering.New(f.actor, f.quotes, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
	requireNoError(t, err)
	f.logistics, err = logistics.New(f.actor, f.orders, f.remote)
	requireNoError(t, err)
	f.finance, err = finance.New(f.actor)
	requireNoError(t, err)
	return f
}

// selection is a customer-confirmed two-line quotation; the fee is deployment-owned and excluded from commission.
func (f *transactionFixture) selection(key string) ordering.PlaceInput {
	return ordering.PlaceInput{QuoteDigest: strings.Repeat("a", 64), Items: []ordering.ConfirmedItem{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, UnitAmountFen: 1000, GoodsAmountFen: 2000}, {ModelID: f.models[1], MaterialID: f.materials[1], Quantity: 1, UnitAmountFen: 500, GoodsAmountFen: 500}}, AddressID: f.addressID, AddressDigest: f.addressDigest, GoodsAmountFen: 2500, ShippingAmountFen: 200, TotalAmountFen: 2700, IdempotencyKey: key, Remark: "original customer terms"}
}

// order reads through the real customer contract after each transition instead of trusting earlier projections.
func (f *transactionFixture) order(t *testing.T, id int64) ordering.Order {
	t.Helper()
	detail, err := f.orders.Get(f.ctx, id, ordering.Customer)
	requireNoError(t, err)
	return detail.Order
}

// placeAndPay exercises genuine order/payment creation and then applies one protocol-verified external result.
func (f *transactionFixture) placeAndPay(t *testing.T, key string) (ordering.Order, payservice.Payment, integration.PaymentResult) {
	t.Helper()
	o, err := f.orders.Place(f.ctx, f.selection(key))
	requireNoError(t, err)
	p, err := f.payments.Create(f.ctx, o.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
	requireNoError(t, err)
	if p.Status != string(domain.Waiting) || p.AmountFen != 2700 || len(f.remote.payments) == 0 {
		t.Fatalf("payment creation did not persist the real commercial amount: %+v", p)
	}
	last := f.remote.payments[len(f.remote.payments)-1]
	if last.ClientIP != "203.0.113.8" || last.Number != p.Number || last.AmountFen != 2700 {
		t.Fatalf("server-owned amount and trusted payer address were not preserved: %+v", last)
	}
	result := integration.PaymentResult{Number: p.Number, State: string(domain.Success), TransactionID: "gateway-" + p.Number, AmountFen: 2700, PaidAt: time.Now().UTC()}
	requireNoError(t, f.payments.ApplyPayment(f.ctx, result))
	o = f.order(t, o.ID)
	if o.Status != string(domain.PendingReview) || o.PaidGoodsAmountFen != 2500 || o.CommissionAmountFen != 250 {
		t.Fatalf("payment did not freeze paid commodity commission separately from freight: %+v", o)
	}
	return o, p, result
}

// requireNoError includes wrapped GoFrame/SQL causes in a failed test without allowing a transaction commit.
func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected failure: %+v", err)
	}
}

// requireCode distinguishes an intended domain denial from an unrelated SQL/setup failure.
func requireCode(t *testing.T, err error, code *bizerr.Code) {
	t.Helper()
	if !bizerr.Is(err, code) {
		t.Fatalf("expected %s; got %+v", code.RuntimeCode(), err)
	}
}

// assertRows checks the actual scoped persisted cardinality, including replay protection.
func assertRows(t *testing.T, model *gdb.Model, expected int) {
	t.Helper()
	n, err := model.Count()
	if err != nil || n != expected {
		t.Fatalf("expected %d scoped rows, got %d: %+v", expected, n, err)
	}
}

// refundRow reads the exact current order's refund, never a shared recovery queue or test residue.
func (f *transactionFixture) refundRow(t *testing.T, orderID int64) entity.Refund {
	t.Helper()
	var row *entity.Refund
	requireNoError(t, dao.Refund.Ctx(f.ctx).Where(do.Refund{OrderId: orderID}).Scan(&row))
	if row == nil {
		t.Fatal("expected one persisted full refund")
	}
	return *row
}

// routeResult binds normalized courier facts to the exact request and provider-assigned test waybill.
func routeResult(shipment logistics.Shipment, state domain.Status, at time.Time) integration.ShipmentResult {
	code := "50"
	if state == domain.Delivered {
		code = "80"
	}
	result := integration.ShipmentResult{Number: shipment.RequestNo, TrackingNo: shipment.TrackingNo, CarrierOrderNo: shipment.RequestNo, State: string(state), PickedUpAt: at.Add(-time.Hour), Events: []integration.ShipmentEvent{{Key: fmt.Sprintf("%s:%s", shipment.RequestNo, state), Type: string(state), Code: code, At: at, Description: "verified test carrier fact"}}}
	if state == domain.Delivered {
		result.DeliveredAt = at
	}
	return result
}

// quoteZeroPricing is an explicitly injected fee policy for real model quotation tests.
type quoteZeroPricing struct{ pricing.Service }

func (quoteZeroPricing) GetPublic(context.Context) (pricing.Policy, error) {
	return pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000}, nil
}

// transactionUsers models customers whose host profiles are not visible to the operator.
type transactionUsers struct{ usercap.Service }

// BatchGet omits unavailable users without disclosing their account data.
func (transactionUsers) BatchGet(_ context.Context, ids []usercap.UserID) (*capmodel.BatchResult[*usercap.UserInfo, usercap.UserID], error) {
	return &capmodel.BatchResult[*usercap.UserInfo, usercap.UserID]{MissingIDs: ids}, nil
}

// transactionPictures is only used for tests without uploaded files.
type transactionPictures struct{ painting.Service }
