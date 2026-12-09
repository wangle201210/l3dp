// This file verifies the existing six-decimal gram quotation boundary without inventing a physical print-size policy.

package modeling

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// TestQuoteMinimumRepresentableWeight distinguishes precision rejection from invalid input and preserves half-up material fees.
func TestQuoteMinimumRepresentableWeight(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		volume string
		weight string
		fen    int64
	}{
		{name: "below-half-microgram", volume: "0.000000499999999"},
		{name: "half-microgram", volume: "0.0000005", weight: "0.000001", fen: 1},
		{name: "one-microgram", volume: "0.000001", weight: "0.000001", fen: 1},
		{name: "ordinary-model", volume: "1", weight: "1.000000", fen: 500000},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			raw, err := json.Marshal(Metrics{VolumeCM3: scenario.volume, Unit: "mm", Watertight: true})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			model := &entity.Model{Id: 1, Extension: "stl", ArchiveStoragePath: "owned/source", ArchivedAt: &now, BaseMetrics: string(raw)}
			material := &entity.Material{Id: 1, DensityGCm3: "1", PricePerGramFen: "500000", PricingParams: `{"weightFactor":"1"}`}
			item, err := quoteLine(QuoteItemInput{ModelID: 1, MaterialID: 1, Quantity: 2}, model, material)
			if scenario.weight == "" {
				if !bizerr.Is(err, domain.CodeModelTooSmall) || bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("positive weight below precision must have an actionable typed error: %+v %v", item, err)
				}
				return
			}
			if err != nil || item.EstimatedWeightG != scenario.weight || item.UnitAmountFen != scenario.fen || item.GoodsAmountFen != 2*scenario.fen {
				t.Fatalf("existing material precision or rounding changed: %+v %v", item, err)
			}
		})
	}
}

// TestTinyReadyModelReturnsPrecisionError measures the real source with the SDK and rejects before applying even a nonzero start fee.
func TestTinyReadyModelReturnsPrecisionError(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("internal", "geometry", "testdata", "thin_box.stl"))
	if err != nil {
		t.Fatal(err)
	}
	withRecoveryModel(t, "thin.stl", body, Config{}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		ready, err := svc.Get(ctx, model.ID)
		if err != nil || ready.Status != string(domain.Ready) || ready.Metrics.VolumeCM3 == "" {
			t.Fatalf("the actual tiny source did not become ready: %+v %v", ready, err)
		}
		code, err := domain.Number("T")
		if err != nil {
			t.Fatal(err)
		}
		materialID, err := dao.Material.Ctx(ctx).Data(do.Material{Code: code, Name: "precision boundary material", DensityGCm3: "1.24", PricePerGramFen: "20", PricingParams: `{"weightFactor":"1"}`}).InsertAndGetId()
		if err != nil {
			t.Fatal(err)
		}
		svc.(*serviceImpl).pricing = testPricing{policy: pricing.Policy{Version: 9, StartFeePerPieceFen: 300, ShippingFeeFen: 800, ExpeditedFeeFen: 1500}}
		quote, err := svc.Quote(ctx, []QuoteItemInput{{ModelID: model.ID, MaterialID: materialID, Quantity: 2}}, true)
		if !bizerr.Is(err, domain.CodeModelTooSmall) || len(quote.Items) != 0 || quote.TotalAmountFen != 0 {
			t.Fatalf("precision rejection used a generic error or exposed a partial quote: %+v %v", quote, err)
		}
		if current := recoveryModelRow(t, ctx, model.ID); current.ParseStatus != string(domain.Ready) {
			t.Fatalf("quotation changed the SDK's valid source result: %+v", current)
		}
	})
}
