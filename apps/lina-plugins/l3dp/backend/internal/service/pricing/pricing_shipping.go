// This file prices the entire parcel from server-calculated decimal weights and one selected SF tariff.

package pricing

import (
	"lina-plugin-l3dp/backend/internal/domain"
	"math"
	"math/big"
)

// ShippingSnapshot freezes only the tariff used for this order, independent of future edits.
type ShippingSnapshot struct {
	ShippingProduct      domain.ShippingProduct `json:"shippingProduct" dc:"顺丰产品，2标快或1特快" eg:"2"`
	ShippingWeightG      int64                  `json:"shippingWeightG" dc:"含包装的整单预计重量，向上取整到克" eg:"1300"`
	PackagingWeightG     int64                  `json:"packagingWeightG" dc:"整单预留包装克数" eg:"200"`
	ShippingFirstWeightG int64                  `json:"shippingFirstWeightG" dc:"首重克数" eg:"1000"`
	ShippingFirstFeeFen  int64                  `json:"shippingFirstFeeFen" dc:"首重费，分" eg:"800"`
	ShippingExtraWeightG int64                  `json:"shippingExtraWeightG" dc:"续重单位，克" eg:"1000"`
	ShippingExtraFeeFen  int64                  `json:"shippingExtraFeeFen" dc:"续重单价，分" eg:"200"`
	ShippingExtraUnits   int64                  `json:"shippingExtraUnits" dc:"本单续重单位数" eg:"1"`
}

// calculateShipping sums before rounding so multiple small items share one package and one first weight.
func calculateShipping(p Policy, in CalculationInput) (ShippingSnapshot, int64, error) {
	s := ShippingSnapshot{PackagingWeightG: p.PackagingWeightG, ShippingProduct: in.ShippingProduct}
	switch in.ShippingProduct {
	case "", domain.SFStandard:
		s.ShippingProduct = domain.SFStandard
		s.ShippingFirstWeightG, s.ShippingFirstFeeFen = p.StandardFirstWeightG, p.ShippingFeeFen
		s.ShippingExtraWeightG, s.ShippingExtraFeeFen = p.StandardExtraWeightG, p.StandardExtraFeeFen
	case domain.SFExpress:
		s.ShippingFirstWeightG, s.ShippingFirstFeeFen = p.ExpressFirstWeightG, p.ExpressFirstFeeFen
		s.ShippingExtraWeightG, s.ShippingExtraFeeFen = p.ExpressExtraWeightG, p.ExpressExtraFeeFen
	default:
		return ShippingSnapshot{}, 0, domain.Invalid()
	}
	weight := new(big.Rat).SetInt64(p.PackagingWeightG)
	for _, line := range in.Lines {
		single, err := domain.PositiveDecimal(line.EstimatedWeightG)
		if err != nil || line.Quantity < 1 || line.Quantity > MaxQuantity {
			return ShippingSnapshot{}, 0, domain.Invalid()
		}
		weight.Add(weight, single.Mul(single, new(big.Rat).SetInt64(int64(line.Quantity))))
	}
	grams, rem := new(big.Int).QuoRem(weight.Num(), weight.Denom(), new(big.Int))
	if rem.Sign() > 0 {
		grams.Add(grams, big.NewInt(1))
	}
	if !grams.IsInt64() {
		return ShippingSnapshot{}, 0, domain.Invalid()
	}
	s.ShippingWeightG = grams.Int64()
	if excess := s.ShippingWeightG - s.ShippingFirstWeightG; excess > 0 {
		s.ShippingExtraUnits = 1 + (excess-1)/s.ShippingExtraWeightG
	}
	if s.ShippingExtraFeeFen > 0 && s.ShippingExtraUnits > (math.MaxInt64-s.ShippingFirstFeeFen)/s.ShippingExtraFeeFen {
		return ShippingSnapshot{}, 0, domain.Invalid()
	}
	return s, s.ShippingFirstFeeFen + s.ShippingExtraUnits*s.ShippingExtraFeeFen, nil
}
