// This file confirms fresh server fee totals at Place, retains immutable pricing evidence and excludes freight/rush from commission.

package integrationtest

import (
	"context"
	"encoding/json"
	"lina-plugin-l3dp/backend/internal/service/orderactivity"
	payservice "lina-plugin-l3dp/backend/internal/service/payment"
	"strings"
	"testing"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/usercap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/catalog"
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
		policy := &feePolicy{policy: pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, Version: 3, StartFeePerPieceFen: 10, ShippingFeeFen: 50, ExpeditedFeeFen: 100, PostProcesses: []pricing.PostProcess{{Code: "polish", Name: "打磨", UnitAmountFen: 20, Enabled: true}}}}
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{size: 1024}, policy, modeling.Config{})
		requireNoError(t, err)
		_, err = dao.Model.Ctx(f.ctx).WhereIn("id", f.models).Data(do.Model{BaseMetrics: `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`}).Update()
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		quoteInputs := []modeling.QuoteItemInput{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, PostProcessCodes: []string{"polish"}}}
		quote, err := models.Quote(f.ctx, quoteInputs, true, "")
		requireNoError(t, err)
		input := ordering.PlaceInput{QuoteDigest: quote.QuoteDigest, Items: []ordering.ConfirmedItem{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, PostProcessCodes: []string{"polish"}, UnitAmountFen: quote.Items[0].UnitAmountFen, GoodsAmountFen: quote.Items[0].GoodsAmountFen}}, AddressID: f.addressID, AddressDigest: f.addressDigest, Expedited: true, GoodsAmountFen: quote.GoodsAmountFen, ShippingAmountFen: quote.ShippingAmountFen, RushAmountFen: quote.RushAmountFen, TotalAmountFen: quote.TotalAmountFen, IdempotencyKey: "fee-confirmation"}
		// Equal delivery prices cannot authorize a different carrier product.
		policy.policy.ExpressFirstFeeFen = policy.policy.ShippingFeeFen
		changed := input
		changed.ShippingProduct = domain.SFExpress
		_, err = orders.Place(f.ctx, changed)
		requireCode(t, err, domain.CodeConflict)
		// A disabled option invalidates the confirmed selection before the digest
		// comparison. Never create an order or silently choose a different service.
		policy.policy.PostProcesses[0].Enabled = false
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeInvalid)
		policy.policy.PostProcesses[0].Enabled = true
		_, err = dao.Material.Ctx(f.ctx).WhereIn("id", f.materials).Data(do.Material{Status: domain.Disabled}).Update()
		requireNoError(t, err)
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeNotFound)
		msg, ok := bizerr.As(err)
		if !ok {
			t.Fatal("missing checkout error")
		}
		ids, ok := msg.Params()["unavailableMaterialIds"].([]int64)
		if !ok || len(ids) != 1 || ids[0] != f.materials[0] {
			t.Fatalf("expected only the submitted unavailable material, got %v", ids)
		}
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		_, err = dao.Material.Ctx(f.ctx).WhereIn("id", f.materials).Data(do.Material{Status: domain.Active}).Update()
		requireNoError(t, err)
		policy.policy.ShippingFeeFen = 51
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeConflict)
		policy.policy.ShippingFeeFen = 50
		// A stale or missing digest must not silently accept different equal-price production instructions.
		missing := input
		missing.QuoteDigest = ""
		_, err = orders.Place(f.ctx, missing)
		requireCode(t, err, domain.CodeConflict)
		policy.policy.PostProcesses[0].Name = "喷漆"
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeConflict)
		policy.policy.PostProcesses[0].Name = "打磨"
		_, err = dao.Material.Ctx(f.ctx).Where(do.Material{Id: f.materials[0]}).Data(do.Material{Color: "黑色", ProcessCode: "SLA", Version: 1}).Update()
		requireNoError(t, err)
		_, err = orders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeConflict)
		updated, err := models.Quote(f.ctx, quoteInputs, true, "")
		requireNoError(t, err)
		if quote.TotalAmountFen != updated.TotalAmountFen || quote.QuoteDigest == updated.QuoteDigest {
			t.Fatal("equal-price change did not invalidate the confirmed specification")
		}
		input.QuoteDigest = updated.QuoteDigest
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
		policy.policy.PostProcesses = nil
		replay, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		if replay.ID != placed.ID {
			t.Fatal("idempotent replay did not recover the original order")
		}
		current, err = orders.Get(f.ctx, placed.ID, ordering.Customer)
		requireNoError(t, err)
		if string(current.Order.FeesSnapshot) != snapshot || current.Items[0].UnitAmountFen != 1030 {
			t.Fatal("live fee policy changed a commercial snapshot")
		}
		for _, view := range []ordering.View{ordering.Platform, ordering.Customer, ordering.Merchant} {
			detail, err := orders.Get(f.ctx, placed.ID, view)
			requireNoError(t, err)
			services := detail.Items[0].PostProcesses
			if len(services) != 1 || services[0].Code != "polish" || services[0].Name != "打磨" || services[0].AmountFen != 40 {
				t.Fatalf("%s lost the purchased service: %+v", view, services)
			}
		}
	})
}

// TestPlaceValidatesAddressAndRemark prevents stale invalid recipients from reaching paid production.
func TestPlaceValidatesAddressAndRemark(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		in := f.selection("address-remark")
		absent := in
		absent.AddressID = 1 << 62
		_, err := f.orders.Place(f.ctx, absent)
		requireCode(t, err, ordering.CodeAddressChanged)
		in.Remark = strings.Repeat("字", 1000)
		address := strings.Repeat("院", 66) + "1号"
		_, err = dao.Address.Ctx(f.ctx).Where(do.Address{Id: f.addressID}).Data(do.Address{Address: address}).Update()
		requireNoError(t, err)
		_, err = f.orders.Place(f.ctx, in)
		requireCode(t, err, ordering.CodeAddressChanged)
		_, err = dao.Address.Ctx(f.ctx).Where(do.Address{Id: f.addressID}).Data(do.Address{Address: strings.Repeat("院", 66) + "12"}).Update()
		requireNoError(t, err)
		_, err = f.orders.Place(f.ctx, in)
		requireCode(t, err, ordering.CodeAddressChanged)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 0)
		in.AddressDigest = domain.AddressDigest("owner", "13800000001", "广东省", "深圳市", "南山区", strings.Repeat("院", 66)+"12")
		tooLong := in
		tooLong.Remark += "字"
		_, err = f.orders.Place(f.ctx, tooLong)
		requireCode(t, err, domain.CodeInvalid)
		placed, err := f.orders.Place(f.ctx, in)
		requireNoError(t, err)
		if placed.Remark != in.Remark {
			t.Fatal("Chinese remark truncated")
		}
		_, err = dao.Address.Ctx(f.ctx).Where(do.Address{Id: f.addressID}).Data(do.Address{ReceiverName: "新的收货人"}).Update()
		requireNoError(t, err)
		replayed, err := f.orders.Place(f.ctx, in)
		requireNoError(t, err)
		if replayed.ID != placed.ID || string(replayed.Receiver) != string(placed.Receiver) {
			t.Fatal("another address edit changed the confirmed order on retry")
		}
		in.IdempotencyKey = "new-address-check"
		_, err = f.orders.Place(f.ctx, in)
		requireCode(t, err, ordering.CodeAddressChanged)
		_, err = dao.Address.Ctx(f.ctx).Where(do.Address{Id: f.addressID}).Delete()
		requireNoError(t, err)
		_, err = f.orders.Place(f.ctx, in)
		requireCode(t, err, ordering.CodeAddressChanged)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 1)
	})
}

// TestZeroPayableQuote rejects only the final zero total without inflating rounded material charges.
func TestZeroPayableQuote(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		policy := &feePolicy{policy: pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000}}
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{}, policy, modeling.Config{})
		requireNoError(t, err)
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[0]}).Data(do.Model{BaseMetrics: `{"volumeCm3":"0.01","unit":"mm","watertight":true}`}).Update()
		requireNoError(t, err)
		_, err = dao.Material.Ctx(f.ctx).Where(do.Material{Id: f.materials[0]}).Data(do.Material{PricePerGramFen: "20", DensityGCm3: "1"}).Update()
		requireNoError(t, err)
		input := []modeling.QuoteItemInput{{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 100}}
		quote, err := models.Quote(f.ctx, input, false, "")
		requireCode(t, err, domain.CodeZeroQuote)
		if quote.QuoteDigest != "" || len(quote.Items) > 0 {
			t.Fatal("zero quote returned checkout credentials")
		}
		policy.policy.ShippingFeeFen = 800
		quote, err = models.Quote(f.ctx, input, false, "")
		requireNoError(t, err)
		if quote.TotalAmountFen != 800 || quote.GoodsAmountFen != 0 {
			t.Fatal("positive checkout incorrectly gained a minimum charge")
		}
	})
}

// TestQuoteMaximumPersistedWeight uses the actual material write path and the order item's six-decimal gram precision.
func TestQuoteMaximumPersistedWeight(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		materials, err := catalog.New(f.actor, struct{ usercap.Service }{}, quotaReadFiles{})
		requireNoError(t, err)
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{size: 1024}, quoteZeroPricing{}, modeling.Config{})
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		_, err = dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[0]}).Data(do.Model{BaseMetrics: `{"volumeCm3":"1","unit":"mm","watertight":true}`}).Update()
		requireNoError(t, err)
		for _, scenario := range []struct {
			factor string
			weight string
		}{
			{factor: "9999999999.9999994", weight: "9999999999.999999"},
			{factor: "9999999999.9999995"},
			{factor: "9999999999.9999999"},
			{factor: "10000000000"},
		} {
			code, err := domain.Number("M")
			requireNoError(t, err)
			material, err := materials.SaveMaterial(f.ctx, 0, catalog.MaterialInput{
				Code: code, Name: "克重上限", Status: string(domain.Active), Density: "1", PricePerGramFen: "1",
				PricingParams: catalog.PricingParams{WeightFactor: scenario.factor},
			})
			requireNoError(t, err)
			quote, err := models.Quote(f.ctx, []modeling.QuoteItemInput{{ModelID: f.models[0], MaterialID: material, Quantity: 1}}, false, "")
			if scenario.weight == "" {
				requireCode(t, err, domain.CodeInvalid)
				if quote.QuoteDigest != "" || len(quote.Items) != 0 {
					t.Fatalf("unrepresentable weight %s returned checkout credentials", scenario.factor)
				}
				continue
			}
			requireNoError(t, err)
			line := quote.Items[0]
			order, err := orders.Place(f.ctx, ordering.PlaceInput{
				AddressID: f.addressID, AddressDigest: f.addressDigest, QuoteDigest: quote.QuoteDigest, IdempotencyKey: code,
				GoodsAmountFen: quote.GoodsAmountFen, TotalAmountFen: quote.TotalAmountFen,
				Items: []ordering.ConfirmedItem{{ModelID: line.ModelID, MaterialID: material, Quantity: 1, UnitAmountFen: line.UnitAmountFen, GoodsAmountFen: line.GoodsAmountFen}},
			})
			requireNoError(t, err)
			if line.EstimatedWeightG != scenario.weight || order.EstimatedWeightG != line.EstimatedWeightG {
				t.Fatalf("maximum representable weight did not persist: quote=%s order=%s", line.EstimatedWeightG, order.EstimatedWeightG)
			}
		}
	})
}

// TestPlaceOneModelWithMultipleMaterials preserves distinct printing lines under one commercial order and one source quota.
func TestPlaceOneModelWithMultipleMaterials(t *testing.T) {
	withTransaction(t, func(t *testing.T, f *transactionFixture) {
		var (
			policy = &feePolicy{policy: pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, Version: 3, StartFeePerPieceFen: 10, ShippingFeeFen: 50, ExpeditedFeeFen: 100, PostProcesses: []pricing.PostProcess{{Code: "polish", Name: "打磨", UnitAmountFen: 20, Enabled: true}}}}
			inputs = []modeling.QuoteItemInput{
				{ModelID: f.models[0], MaterialID: f.materials[0], Quantity: 2, PostProcessCodes: []string{"polish"}},
				{ModelID: f.models[0], MaterialID: f.materials[1], Quantity: 3, PostProcessCodes: []string{"polish"}},
			}
		)
		_, err := dao.Model.Ctx(f.ctx).Where(do.Model{Id: f.models[0]}).Data(do.Model{SizeBytes: modeling.MaxUploadBytes, BaseMetrics: `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`}).Update()
		requireNoError(t, err)
		_, err = dao.Material.Ctx(f.ctx).Where(do.Material{Id: f.materials[0]}).Data(do.Material{Name: "PLA", ProcessCode: "FDM"}).Update()
		requireNoError(t, err)
		_, err = dao.Material.Ctx(f.ctx).Where(do.Material{Id: f.materials[1]}).Data(do.Material{Name: "Resin", ProcessCode: "SLA", DensityGCm3: "2", PricePerGramFen: "2000"}).Update()
		requireNoError(t, err)
		models, err := modeling.New(f.actor, quotaReadFiles{}, quotaReadStorage{size: modeling.MaxUploadBytes}, policy, modeling.Config{})
		requireNoError(t, err)
		orders, err := ordering.New(f.actor, models, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		quote, err := models.Quote(f.ctx, inputs, true, "")
		requireNoError(t, err)
		if quote.SourceSizeBytes != modeling.MaxUploadBytes || len(quote.Items) != 2 || quote.GoodsAmountFen != 14150 || quote.ShippingAmountFen != 50 || quote.RushAmountFen != 100 || quote.TotalAmountFen != 14300 {
			t.Fatalf("one model's materials multiplied source bytes or whole-order fees: %+v", quote)
		}
		input := ordering.PlaceInput{QuoteDigest: quote.QuoteDigest, AddressID: f.addressID, AddressDigest: f.addressDigest, Expedited: true, GoodsAmountFen: quote.GoodsAmountFen, ShippingAmountFen: quote.ShippingAmountFen, RushAmountFen: quote.RushAmountFen, TotalAmountFen: quote.TotalAmountFen, IdempotencyKey: "one-model-multiple-materials"}
		for i, line := range quote.Items {
			input.Items = append(input.Items, ordering.ConfirmedItem{ModelID: line.ModelID, MaterialID: line.MaterialID, Quantity: line.Quantity, UnitAmountFen: line.UnitAmountFen, GoodsAmountFen: line.GoodsAmountFen, PostProcessCodes: inputs[i].PostProcessCodes})
		}
		placed, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		replayed, err := orders.Place(f.ctx, input)
		requireNoError(t, err)
		if replayed.ID != placed.ID {
			t.Fatal("replaying the multi-material order allocated another order")
		}
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.actor.customer}), 1)
		assertRows(t, dao.OrderItem.Ctx(f.ctx).Where(do.OrderItem{OrderId: placed.ID, ModelId: f.models[0]}), 2)
		for _, view := range []ordering.View{ordering.Customer, ordering.Merchant, ordering.Platform} {
			detail, err := orders.Get(f.ctx, placed.ID, view)
			requireNoError(t, err)
			if len(detail.Items) != 2 || detail.Items[0].ID == detail.Items[1].ID || detail.Order.ItemCount != 2 || detail.Order.Quantity != 5 || detail.Order.EstimatedWeightG != "8.000000" || detail.Order.GoodsAmountFen != 14150 || detail.Order.TotalAmountFen != 14300 {
				t.Fatalf("%s detail lost independent material lines or production totals: %+v", view, detail)
			}
			for i, line := range detail.Items {
				want := quote.Items[i]
				if line.ModelID != want.ModelID || line.MaterialID != want.MaterialID || line.Quantity != want.Quantity || line.UnitAmountFen != want.UnitAmountFen || line.GoodsAmountFen != want.GoodsAmountFen {
					t.Fatalf("%s line %d replaced a material's price or quantity: %+v", view, i, line)
				}
				var material struct {
					ID          int64  `json:"id"`
					ProcessCode string `json:"processCode"`
				}
				requireNoError(t, json.Unmarshal(line.Material, &material))
				if material.ID != inputs[i].MaterialID || material.ProcessCode != []string{"FDM", "SLA"}[i] || !json.Valid(line.PrintSpec) {
					t.Fatalf("%s line %d lost immutable material/process/model evidence: %+v", view, i, line)
				}
			}
		}
		otherModels, err := modeling.New(f.other, quotaReadFiles{}, quotaReadStorage{}, policy, modeling.Config{})
		requireNoError(t, err)
		otherOrders, err := ordering.New(f.other, otherModels, orderactivity.New(), f.payments, transactionUsers{}, transactionPictures{})
		requireNoError(t, err)
		_, err = otherModels.Quote(f.ctx, inputs, true, "")
		requireCode(t, err, domain.CodeNotFound)
		_, err = otherOrders.Get(f.ctx, placed.ID, ordering.Customer)
		requireCode(t, err, domain.CodeNotFound)
		input.AddressID = f.otherAddressID
		input.AddressDigest = f.otherAddressDigest
		input.IdempotencyKey = "foreign-multi-material-model"
		_, err = otherOrders.Place(f.ctx, input)
		requireCode(t, err, domain.CodeNotFound)
		assertRows(t, dao.Order.Ctx(f.ctx).Where(do.Order{CustomerId: f.other.customer}), 0)
	})
}
