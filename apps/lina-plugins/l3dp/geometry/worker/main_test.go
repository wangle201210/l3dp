//go:build ignore

// These independent-worker tests execute the real pinned SDK against its actual fixtures and inspect only verified output.
package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	volume3d "github.com/wangle201210/volume3D"
)

// TestWorkerUsesActualSDK covers every supported extension, source units, kernel identity and thin STL precision.
func TestWorkerUsesActualSDK(t *testing.T) {
	root := os.Getenv("L3DP_VOLUME3D_SDK")
	if root == "" {
		t.Fatal("the build tool must supply the explicitly verified SDK fixture directory")
	}
	for _, tc := range []struct {
		file    string
		format  volume3d.Format
		volume  float64
		backend string
		assumed bool
	}{
		{"testdata/samples/cube_binary.stl", volume3d.FormatSTL, 8, "manifold", true},
		{"testdata/samples/red_cube_blue_cylinder.step", volume3d.FormatSTEP, 1.7853981633974477, "opencascade", false},
		{"testdata/samples/red_cube_blue_cylinder.step", volume3d.FormatSTP, 1.7853981633974477, "opencascade", false},
		{"testdata/regression/fixtures/thin_box.stl", volume3d.FormatSTL, 2.4000000742264067e-12, "manifold", true},
	} {
		t.Run(string(tc.format)+"/"+tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			var output, diagnostic bytes.Buffer
			if exit := execute(bytes.NewReader(data), &output, &diagnostic, tc.format, 2_000_000); exit != 0 {
				t.Fatalf("SDK worker failed exit=%d diagnostic=%s", exit, diagnostic.String())
			}
			var result metrics
			if err = json.Unmarshal(output.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			volume, err := strconv.ParseFloat(result.VolumeCM3, 64)
			if err != nil || math.Abs(volume-tc.volume) > math.Abs(tc.volume)*1e-12 || result.Backend != tc.backend || result.SDKRevision != sdkRevision || result.UnitAssumed != tc.assumed || len(result.SHA256) != 64 {
				t.Fatalf("actual SDK result: %+v %v", result, err)
			}
		})
	}
}

// TestDecimalPreservesPositiveMetrics prevents fixed-scale rounding from reducing valid thin geometry to zero or changing its magnitude.
func TestDecimalPreservesPositiveMetrics(t *testing.T) {
	for _, value := range []float64{math.SmallestNonzeroFloat64, 1e-30, 2.4e-12, 1.25, 1e30} {
		encoded := decimal(value)
		decoded, err := strconv.ParseFloat(encoded, 64)
		if err != nil || decoded != value || decoded <= 0 || strings.ContainsAny(encoded, "eE") {
			t.Fatalf("geometry decimal lost round-trip precision: %g => %q => %g (%v)", value, encoded, decoded, err)
		}
	}
}

// TestWorkerRejectsBadSources never emits a geometry result when the actual SDK rejects the source.
func TestWorkerRejectsBadSources(t *testing.T) {
	for _, format := range []volume3d.Format{volume3d.FormatSTL, volume3d.FormatSTEP, volume3d.FormatSTP} {
		var output, diagnostic bytes.Buffer
		if exit := execute(bytes.NewBufferString("invalid source"), &output, &diagnostic, format, 2_000_000); exit != 2 || output.Len() != 0 {
			t.Fatalf("bad %s emitted success: exit=%d %s", format, exit, output.String())
		}
	}
}

// TestWorkerRejectsRemovedFormats guards direct executable calls even though the upstream SDK still supports these formats.
func TestWorkerRejectsRemovedFormats(t *testing.T) {
	for _, format := range []volume3d.Format{"obj", "3mf"} {
		var output, diagnostic bytes.Buffer
		if exit := execute(bytes.NewBufferString("unsupported source"), &output, &diagnostic, format, 2_000_000); exit != 2 || output.Len() != 0 {
			t.Fatalf("removed format emitted metrics: format=%s exit=%d output=%s", format, exit, output.String())
		}
	}
}
