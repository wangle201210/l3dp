// This file verifies quotation precision and the separation of measured solids from archived model bytes.

package modeling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
	"lina-plugin-l3dp/backend/internal/service/pricing"
)

// TestSTLRepairPreservesArchiveAndOrder exercises the real SDK, preview and checkout using a cube with one repeated facet.
func TestSTLRepairPreservesArchiveAndOrder(t *testing.T) {
	var (
		first, _, _ = strings.Cut(cubeSTL, "endfacet\n")
		source      = []byte(first + "endfacet\n" + strings.TrimPrefix(cubeSTL, "solid cube\n"))
		hash        = sha256.Sum256(source)
	)
	withRecoveryModel(t, "duplicate.stl", source, Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		before := recoveryModelRow(t, ctx, model.ID)
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		var (
			row    = recoveryModelRow(t, ctx, model.ID)
			want   = Metrics{VolumeCM3: "1", DimensionsMM: [3]string{"10", "10", "10"}, Unit: "mm", UnitAssumed: true, Watertight: true, Triangles: 13}
			stored geometry.Metrics
		)
		if err := json.Unmarshal([]byte(row.BaseMetrics), &stored); err != nil || !stored.Repaired || row.ParseVersion != geometry.Version {
			t.Fatalf("repair provenance missing: %+v %v", row, err)
		}
		ready, err := svc.Get(ctx, model.ID)
		if err != nil || ready.Status != string(domain.Ready) || ready.Metrics != want || row.AttemptCount != 1 || row.SourceFailureCount != 0 {
			t.Fatalf("repaired cube was not measured once: %+v %v", ready, err)
		}
		preview, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		if data := readPreview(t, preview); !bytes.Equal(data, source) || row.ArchiveStoragePath != before.ArchiveStoragePath || row.Sha256 != hex.EncodeToString(hash[:]) || storage.Service.(*testStorage).puts != 1 {
			t.Fatal("measurement rewrote the archive or preview")
		}

		materialID, err := dao.Material.Ctx(ctx).Data(do.Material{Code: "repair-test-material", Name: "PLA", DensityGCm3: "1.24", PricePerGramFen: "20", PricingParams: `{"weightFactor":"1"}`, Status: domain.Active}).InsertAndGetId()
		if err != nil {
			t.Fatal(err)
		}
		input := []QuoteItemInput{{ModelID: model.ID, MaterialID: materialID, Quantity: 3}}
		quote, err := svc.Quote(ctx, input, false, "")
		if err != nil || quote.TotalAmountFen != 75 || quote.SourceSizeBytes != int64(len(source)) || quote.QuoteDigest == "" {
			t.Fatalf("repaired cube changed the price or source quota: %+v %v", quote, err)
		}
		checkout, err := svc.QuoteForOrder(ctx, input, false, "")
		if err != nil || checkout.QuoteDigest != quote.QuoteDigest || len(checkout.Items) != 1 {
			t.Fatalf("checkout changed the quote: %+v %v", checkout, err)
		}
		var (
			item  = checkout.Items[0]
			spec  printSpec
			price pricingSnapshot
		)
		if err := json.Unmarshal(item.PrintSpec, &spec); err != nil || spec.Metrics != want || spec.SHA256 != row.Sha256 || spec.ParseVersion != geometry.Version || bytes.Contains(item.PrintSpec, []byte(`"repaired"`)) {
			t.Fatalf("print specification diverged from source and measurement: %s %v", item.PrintSpec, err)
		}
		if err := json.Unmarshal(item.PricingSnapshot, &price); err != nil || price.VolumeCM3 != want.VolumeCM3 || price.EstimatedWeightG != "1.240000" || price.GoodsAmountFen != 75 {
			t.Fatalf("pricing diverged from measured cube: %s %v", item.PricingSnapshot, err)
		}
	})
}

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
			item, err := quoteLine(QuoteItemInput{ModelID: 1, MaterialID: 1, Quantity: 2}, model, material, 0)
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
		svc.(*serviceImpl).pricing = testPricing{policy: pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000, Version: 9, StartFeePerPieceFen: 300, ShippingFeeFen: 800, ExpeditedRateBps: 2000}}
		quote, err := svc.Quote(ctx, []QuoteItemInput{{ModelID: model.ID, MaterialID: materialID, Quantity: 2}}, true, "")
		if !bizerr.Is(err, domain.CodeModelTooSmall) || len(quote.Items) != 0 || quote.TotalAmountFen != 0 {
			t.Fatalf("precision rejection used a generic error or exposed a partial quote: %+v %v", quote, err)
		}
		if current := recoveryModelRow(t, ctx, model.ID); current.ParseStatus != string(domain.Ready) {
			t.Fatalf("quotation changed the SDK's valid source result: %+v", current)
		}
	})
}

// TestMeasurementMode checks the actual stored measurement path from the plugin config.
func TestMeasurementMode(t *testing.T) {
	cad, err := os.ReadFile(filepath.Join("internal", "geometry", "testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		source  []byte
		config  Config
		version string
	}{
		{"default.stl", []byte(cubeSTL), Config{}, geometry.Version + "-fast"},
		{"strict.stl", []byte(cubeSTL), Config{StrictSTL: true}, geometry.Version},
		{"default.stp", cad, Config{}, geometry.Version + "-fast"},
		{"default.step", cad, Config{StrictSTL: true}, geometry.Version + "-fast"},
		{"strict.step", cad, Config{StrictCAD: true}, geometry.Version},
		{"strict.stp", cad, Config{StrictCAD: true}, geometry.Version},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withRecoveryModel(t, tc.name, tc.source, tc.config, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
				if err := svc.Process(ctx, model.ID); err != nil {
					t.Fatal(err)
				}
				row := recoveryModelRow(t, ctx, model.ID)
				if row.ParseStatus != string(domain.Ready) || row.ParseVersion != tc.version {
					t.Fatalf("unexpected result: %s %s", row.ParseStatus, row.ParseVersion)
				}
				material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: "mode-test-material", Name: "PLA", DensityGCm3: "1.24", PricePerGramFen: "20", PricingParams: `{"weightFactor":"1"}`, Status: domain.Active}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				checkout, err := svc.QuoteForOrder(ctx, []QuoteItemInput{{ModelID: model.ID, MaterialID: material, Quantity: 3}}, false, "")
				if err != nil || len(checkout.Items) != 1 || checkout.TotalAmountFen != 75 {
					t.Fatalf("invalid quote: %+v %v", checkout, err)
				}
				var spec printSpec
				var stored geometry.Metrics
				if err := json.Unmarshal([]byte(row.BaseMetrics), &stored); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(checkout.Items[0].PrintSpec, &spec); err != nil || spec.ParseVersion != tc.version || spec.Metrics.VolumeCM3 != stored.VolumeCM3 {
					t.Fatalf("wrong measurement path: %+v %v", spec, err)
				}
			})
		})
	}
}
