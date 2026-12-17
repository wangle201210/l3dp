// This file validates policy and computes exact fees from one immutable policy value without external reads.

package pricing

import (
	"math"
	"regexp"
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
	if p.Version < 0 || len(p.PostProcesses) > MaxPostProcesses {
		return domain.Invalid()
	}
	for _, fee := range []int64{p.StartFeePerPieceFen, p.ShippingFeeFen, p.StandardExtraFeeFen, p.ExpressFirstFeeFen, p.ExpressExtraFeeFen, p.ExpeditedFeeFen} {
		if fee < 0 || fee > MaxFeeFen {
			return domain.Invalid()
		}
	}
	seen := make(map[string]struct{}, len(p.PostProcesses))
	for _, option := range p.PostProcesses {
		if !codePattern.MatchString(option.Code) || strings.TrimSpace(option.Name) != option.Name || utf8.RuneCountInString(option.Name) < 1 || utf8.RuneCountInString(option.Name) > 64 || option.UnitAmountFen < 0 || option.UnitAmountFen > MaxFeeFen {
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

// Calculate applies optional services per piece and shipping/expedite once per order, never from client amounts.
func Calculate(p Policy, in CalculationInput) (Calculation, error) {
	if err := Validate(p); err != nil {
		return Calculation{}, err
	}
	if len(in.Lines) < 1 || len(in.Lines) > MaxLines {
		return Calculation{}, domain.Invalid()
	}
	options := make(map[string]PostProcess, len(p.PostProcesses))
	for _, option := range p.PostProcesses {
		if option.Enabled {
			options[option.Code] = option
		}
	}
	shipping, fee, err := calculateShipping(p, in)
	if err != nil {
		return Calculation{}, err
	}
	out := Calculation{PolicyVersion: p.Version, Lines: make([]LineFees, 0, len(in.Lines)), ShippingFeeFen: fee, Shipping: shipping}
	if in.Expedited {
		out.ExpeditedFeeFen = p.ExpeditedFeeFen
	}
	for _, line := range in.Lines {
		if len(line.PostProcessCodes) > MaxPostProcesses {
			return Calculation{}, domain.Invalid()
		}
		fees := LineFees{StartFeeFen: p.StartFeePerPieceFen * int64(line.Quantity), PostProcesses: []SelectedProcess{}}
		seen := make(map[string]struct{}, len(line.PostProcessCodes))
		for _, code := range line.PostProcessCodes {
			option, exists := options[code]
			if !exists {
				return Calculation{}, domain.Invalid()
			}
			if _, duplicate := seen[code]; duplicate {
				return Calculation{}, domain.Invalid()
			}
			seen[code] = struct{}{}
			amount := option.UnitAmountFen * int64(line.Quantity)
			next, err := add(fees.PostProcessFen, amount)
			if err != nil {
				return Calculation{}, err
			}
			fees.PostProcessFen = next
			fees.PostProcesses = append(fees.PostProcesses, SelectedProcess{Code: code, Name: option.Name, UnitAmountFen: option.UnitAmountFen, AmountFen: amount})
		}
		var err error
		out.StartFeeFen, err = add(out.StartFeeFen, fees.StartFeeFen)
		if err != nil {
			return Calculation{}, err
		}
		out.PostProcessFen, err = add(out.PostProcessFen, fees.PostProcessFen)
		if err != nil {
			return Calculation{}, err
		}
		out.Lines = append(out.Lines, fees)
	}
	for _, amount := range []int64{out.StartFeeFen, out.PostProcessFen, out.ShippingFeeFen, out.ExpeditedFeeFen} {
		next, err := add(out.TotalFeeFen, amount)
		if err != nil {
			return Calculation{}, err
		}
		out.TotalFeeFen = next
	}
	return out, nil
}
