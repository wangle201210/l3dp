// This file checks exact currency conversion and spreadsheet formula defenses across edge values and control-prefixed text.

package ordering

import (
	"math"
	"testing"
)

// TestCSVSpreadsheetSafety preserves ordinary identifiers but prefixes formula-capable text even after whitespace or controls.
func TestCSVSpreadsheetSafety(t *testing.T) {
	for _, value := range []string{"=SUM(1,2)", " +1", "\t-1", "\r\n@IMPORT", "\ufeff=cmd", "\u200b=cmd"} {
		if got := csvText(value); got != "'"+value {
			t.Fatalf("unsafe CSV formula %q => %q", value, got)
		}
	}
	for _, value := range []string{"PLA", "订单001", "normal,quoted\"text", ""} {
		if got := csvText(value); got != value {
			t.Fatalf("ordinary text changed: %q", got)
		}
	}
}

// TestExactYuanFormat includes values beyond JavaScript's exact integer range and the signed minimum without float conversion.
func TestExactYuanFormat(t *testing.T) {
	for _, tc := range []struct {
		fen      int64
		expected string
	}{{0, "0.00"}, {1, "0.01"}, {123, "1.23"}, {-1, "-0.01"}, {9007199254740993, "90071992547409.93"}, {math.MinInt64, "-92233720368547758.08"}} {
		if actual := yuan(tc.fen); actual != tc.expected {
			t.Fatalf("%d => %q want %q", tc.fen, actual, tc.expected)
		}
	}
}
