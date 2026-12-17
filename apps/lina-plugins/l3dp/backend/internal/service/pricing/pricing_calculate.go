// This file validates policy and computes exact fees from one immutable policy value without external reads.

package pricing

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"lina-plugin-l3dp/backend/internal/domain"
)

// codePattern is deliberately small enough for stable request and order snapshots.
var codePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Validate rejects malformed fee policies, duplicate codes and money outside explicit technical limits.
func Validate(p Policy) error {
	for _, weight := range []int64{p.StandardFirstWeightG, p.StandardExtraWeightG, p.ExpressFirstWeightG, p.ExpressExtraWeightG} {
		if weight < 1 || weight > 1_000_000 {
			return domain.Invalid()
		}
	}
	if p.PackagingWeightG < 0 || p.PackagingWeightG > 1_000_000 {
		return domain.Invalid()
	}
	if p.ExpeditedRateBps < 0 || p.ExpeditedRateBps > 10000 || p.Version < 0 || len(p.PostProcesses) > MaxPostProcesses {
		return domain.Invalid()
	}
	for _, fee := range []int64{p.MinimumMaterialFen, p.StartFeePerPieceFen, p.ShippingFeeFen, p.StandardExtraFeeFen, p.ExpressFirstFeeFen, p.ExpressExtraFeeFen} {
		if fee < 0 || fee > MaxFeeFen {
			return domain.Invalid()
		}
	}
	seen := make(map[string]struct{}, len(p.PostProcesses))
	for _, option := range p.PostProcesses {
		if !codePattern.MatchString(option.Code) || strings.TrimSpace(option.Name) != option.Name || utf8.RuneCountInString(option.Name) < 1 || utf8.RuneCountInString(option.Name) > 64 || option.RateBps < 0 || option.RateBps > 10000 {
			return domain.Invalid()
		}
		if _, exists := seen[option.Code]; exists {
			return domain.Invalid()
		}
		seen[option.Code] = struct{}{}
	}
	return nil
}

// add checks every addition so callers never observe wrapped integer money.
func add(a, b int64) (int64, error) {
	if a < 0 || b < 0 || b > math.MaxInt64-a {
		return 0, domain.Invalid()
	}
	return a + b, nil
}

// roundedCharge rounds the exact percentage directly up to a multiple of 50 fen.
// Split the dividend first so even the largest allowed base cannot overflow when multiplied.
func roundedCharge(base, rate int64) (int64, error) {
	const step int64 = 50
	const denominator = 10000 * step
	if base < 0 || rate < 0 || rate > 10000 {
		return 0, domain.Invalid()
	}
	units := base/denominator*rate + (base%denominator*rate+denominator-1)/denominator
	if units > math.MaxInt64/step {
		return 0, domain.Invalid()
	}
	return units * step, nil
}

// selectedProcesses charges each option once and rejects differing per-line selections.
func selectedProcesses(p Policy, lines []LineInput, base int64) ([]SelectedProcess, int64, error) {
	codes := lines[0].PostProcessCodes
	if len(codes) > MaxPostProcesses {
		return nil, 0, domain.Invalid()
	}
	for _, line := range lines[1:] {
		if !slices.Equal(codes, line.PostProcessCodes) {
			return nil, 0, domain.Invalid()
		}
	}
	var (
		options  = make(map[string]PostProcess, len(p.PostProcesses))
		selected = make([]SelectedProcess, 0, len(codes))
		total    int64
	)
	for _, opt := range p.PostProcesses {
		if opt.Enabled {
			options[opt.Code] = opt
		}
	}
	for _, code := range codes {
		opt, ok := options[code]
		if !ok {
			return nil, 0, domain.Invalid()
		}
		delete(options, code)
		fee, err := roundedCharge(base, opt.RateBps)
		if err != nil {
			return nil, 0, err
		}
		total, err = add(total, fee)
		if err != nil {
			return nil, 0, err
		}
		selected = append(selected, SelectedProcess{Code: code, Name: opt.Name, RateBps: opt.RateBps, AmountFen: fee})
	}
	return selected, total, nil
}

// Calculate applies each independent percentage to the same material plus setup base.
func Calculate(p Policy, in CalculationInput) (Calculation, error) {
	if err := Validate(p); err != nil {
		return Calculation{}, err
	}
	if len(in.Lines) < 1 || len(in.Lines) > MaxLines {
		return Calculation{}, domain.Invalid()
	}
	shipping, fee, err := calculateShipping(p, in)
	if err != nil {
		return Calculation{}, err
	}
	out := Calculation{PolicyVersion: p.Version, Lines: make([]LineFees, 0, len(in.Lines)), ShippingFeeFen: fee, Shipping: shipping}
	for _, line := range in.Lines {
		amount := p.StartFeePerPieceFen * int64(line.Quantity)
		out.StartFeeFen += amount
		out.Lines = append(out.Lines, LineFees{StartFeeFen: amount})
	}
	out.BasePrintingFen, err = add(in.MaterialGoodsAmountFen, out.StartFeeFen)
	if err != nil {
		return Calculation{}, err
	}
	out.PostProcesses, out.PostProcessFen, err = selectedProcesses(p, in.Lines, out.BasePrintingFen)
	if err != nil {
		return Calculation{}, err
	}
	if in.Expedited {
		out.ExpeditedRateBps = p.ExpeditedRateBps
		out.ExpeditedFeeFen, err = roundedCharge(out.BasePrintingFen, p.ExpeditedRateBps)
		if err != nil {
			return Calculation{}, err
		}
	}
	for _, amount := range []int64{out.StartFeeFen, out.PostProcessFen, out.ShippingFeeFen, out.ExpeditedFeeFen} {
		out.TotalFeeFen, err = add(out.TotalFeeFen, amount)
		if err != nil {
			return Calculation{}, err
		}
	}
	if _, err = add(in.MaterialGoodsAmountFen, out.TotalFeeFen); err != nil {
		return Calculation{}, err
	}
	return out, nil
}
