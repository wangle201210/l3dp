// This file confirms fresh server fee totals at Place, retains immutable pricing evidence and excludes freight/rush from commission.

package integrationtest

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
	"testing"

	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/modeling"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// feePolicy is a test-owned mutable versioned policy; only the public pricing contract is substituted.
type feePolicy struct {
	pricing.Service
	policy pricing.Policy
}

func (p *feePolicy) GetPublic(context.Context) (pricing.Policy, error) { return p.policy, nil }

// TestPlaceFeeConfirmationAndCommission uses real model quotation, order/payment owners and real DB snapshots throughout.
func TestPlaceFeeConfirmationAndCommission(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		policy := &feePolicy{policy: pricing.Policy{Version: 3, StartFeePerPieceFen: 10, ShippingFeeFen: 50, ExpeditedFeeFen: 100, PostProcesses: []pricing.PostProcess{{Code: "polish", Name: "打磨", UnitAmountFen: 20, Enabled: true}}}}
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{}, policy, modeling.Config{})
		requireNoError(t, err)
		_, err = dao.Model.Ctx(f.ctx).WhereIn("id", f.models).Data(do.Model{BaseMetrics: `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`}).Update()
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, orderactivity.New(), ordering.Config{})
		requireNoError(t, err)
		quoteInputs := []modeling.QuoteItemInput{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, PostProcessCodes: []string{"polish"}}}
		quote, err := models.Quote(f.ctx, quoteInputs, true)
		requireNoError(t, err)
		input := ordering.PlaceInput{Items: []ordering.ConfirmedItem{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, PostProcessCodes: []string{"polish"}, UnitAmountFen: quote.Items[0].UnitAmountFen, GoodsAmountFen: quote.Items[0].GoodsAmountFen}}, AddressID: f.addressID, Expedited: true, GoodsAmountFen: quote.GoodsAmountFen, ShippingAmountFen: quote.ShippingAmountFen, RushAmountFen: quote.RushAmountFen, TotalAmountFen: quote.TotalAmountFen, IdempotencyKey: "fee-confirmation"}
		policy.policy.ShippingFeeFen = 51
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeConflict)
		policy.policy.ShippingFeeFen = 50
		for _, kind := range []string{"shipping", "rush", "total"} {
			wrong := input
			wrong.IdempotencyKey = "wrong-" + kind
			switch kind {
			case "shipping":
				wrong.ShippingAmountFen--
			case "rush":
				wrong.RushAmountFen--
			case "total":
				wrong.TotalAmountFen--
			}
			_, err = orders.Place(f.ctx, wrong)
			requireCode(t, err, domain.CodeConflict)
		}
		placed, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		if placed.GoodsAmountFen != 2060 || placed.ShippingAmountFen != 50 || placed.RushAmountFen != 100 || placed.TotalAmountFen != 2210 || !json.Valid(placed.FeesSnapshot) {
			t.Fatalf("fees not frozen in commercial order: %+v", placed)
		}
		payment, err := f.payments.Create(f.ctx, placed.ID, payservice.CreateInput{Channel: integration.ChannelWXNative, ClientIP: "203.0.113.8"})
		requireNoError(t, err)
		requireNoError(t, f.payments.ApplyPayment(f.ctx, integrationPayment(payment.Number, 2210)))
		current, err := orders.Get(f.ctx, placed.ID, ordering.Customer)
		requireNoError(t, err)
		if current.Order.PaidGoodsAmountFen != 2060 || current.Order.CommissionAmountFen != 206 {
			t.Fatalf("shipping or rush entered commission basis: %+v", current.Order)
		}
		snapshot := string(current.Order.FeesSnapshot)
		policy.policy.Version = 4
		policy.policy.StartFeePerPieceFen = 999
		current, err = orders.Get(f.ctx, placed.ID, ordering.Customer)
		requireNoError(t, err)
		if string(current.Order.FeesSnapshot) != snapshot || current.Items[0].UnitAmountFen != 1030 {
			t.Fatal("live fee policy changed a commercial snapshot")
		}
	})
}
