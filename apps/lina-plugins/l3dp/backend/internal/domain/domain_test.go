// This file verifies exact fen rounding and overflow rejection independently of integrations.

package domain

import (
	"math/big"
	"testing"
)

// TestCommission verifies product-paid commissions at half-fen boundaries and large values.
func TestCommission(t *testing.T) {
	for _, tc := range []struct {
		goods int64
		rate  int
		want  int64
	}{{10000, 1000, 1000}, {5, 1000, 1}, {4, 1000, 0}, {9007199254740993, 1000, 900719925474099}, {100, 0, 0}} {
		got, err := Commission(tc.goods, tc.rate)
		if err != nil || got != tc.want {
			t.Fatalf("Commission(%d,%d)=%d,%v want %d", tc.goods, tc.rate, got, err, tc.want)
		}
	}
	for _, v := range []string{"NaN", "1/2", "1e6", "-1", "0", ""} {
		if _, err := PositiveDecimal(v); err == nil {
			t.Fatalf("accepted invalid decimal %q", v)
		}
	}
	if _, err := RoundFen(new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), 64))); err == nil {
		t.Fatal("overflow was accepted")
	}
}
