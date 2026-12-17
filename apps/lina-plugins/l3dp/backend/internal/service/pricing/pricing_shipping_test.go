// These tests keep decimal weight, one-time packaging and each SF product's tariff independent of production speed.

package pricing

import (
	"lina-plugin-l3dp/backend/internal/domain"
	"testing"
)

// TestShippingSteps covers the first gram past each threshold, including fractional multi-line totals.
func TestShippingSteps(t *testing.T) {
	p := Policy{PackagingWeightG: 200, ShippingFeeFen: 800, StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, StandardExtraFeeFen: 200, ExpressFirstWeightG: 500, ExpressFirstFeeFen: 1200, ExpressExtraWeightG: 250, ExpressExtraFeeFen: 300, ExpeditedRateBps: 2000}
	for _, tc := range []struct {
		product           domain.ShippingProduct
		weight            string
		grams, units, fee int64
	}{
		{"", "800", 1000, 0, 800}, {domain.SFStandard, "800.000001", 1001, 1, 1000}, {domain.SFStandard, "1800", 2000, 1, 1000}, {domain.SFStandard, "1800.01", 2001, 2, 1200},
		{domain.SFExpress, "300", 500, 0, 1200}, {domain.SFExpress, "550", 750, 1, 1500}, {domain.SFExpress, "550.01", 751, 2, 1800},
	} {
		out, err := Calculate(p, CalculationInput{MaterialGoodsAmountFen: 5000, ShippingProduct: tc.product, Lines: []LineInput{{EstimatedWeightG: tc.weight, Quantity: 1}}, Expedited: true})
		if err != nil || out.ShippingFeeFen != tc.fee || out.Shipping.ShippingWeightG != tc.grams || out.Shipping.ShippingExtraUnits != tc.units || out.TotalFeeFen != tc.fee+1000 {
			t.Fatalf("case %+v: %+v %v", tc, out, err)
		}
	}
	in := CalculationInput{Lines: []LineInput{{EstimatedWeightG: "399.9", Quantity: 2}, {EstimatedWeightG: "0.2", Quantity: 1}}}
	out, err := Calculate(p, in)
	if err != nil || out.Shipping.ShippingProduct != domain.SFStandard || out.Shipping.ShippingWeightG != 1000 || out.ShippingFeeFen != 800 {
		t.Fatalf("rounded before summing: %+v %v", out, err)
	}
	in.ShippingProduct = "3"
	if _, err = Calculate(p, in); err == nil {
		t.Fatal("unknown product accepted")
	}
	in.ShippingProduct = domain.SFExpress
	p.ExpressExtraWeightG = 0
	if _, err = Calculate(p, in); err == nil {
		t.Fatal("zero step accepted")
	}
	p.ExpressExtraWeightG = 1
	p.ExpressExtraFeeFen = MaxFeeFen
	in.Lines[0].EstimatedWeightG = "9999999999"
	if _, err = Calculate(p, in); err == nil {
		t.Fatal("overflow accepted")
	}
}
