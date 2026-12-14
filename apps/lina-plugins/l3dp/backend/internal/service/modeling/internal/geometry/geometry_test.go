// This file verifies real source parsing with a known one-cubic-centimeter closed cube and malformed inputs.

package geometry

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type point [3]float64

// cube defines a consistently oriented closed10mm cube independently of any parser implementation.
func cube() ([]point, [][3]int) {
	return []point{{0, 0, 0}, {10, 0, 0}, {10, 10, 0}, {0, 10, 0}, {0, 0, 10}, {10, 0, 10}, {10, 10, 10}, {0, 10, 10}}, [][3]int{{0, 2, 1}, {0, 3, 2}, {4, 5, 6}, {4, 6, 7}, {0, 1, 5}, {0, 5, 4}, {3, 7, 6}, {3, 6, 2}, {0, 4, 7}, {0, 7, 3}, {1, 2, 6}, {1, 6, 5}}
}
func cubeSTL(binaryFormat bool) []byte {
	vertices, faces := cube()
	if binaryFormat {
		data := make([]byte, 84+50*len(faces))
		binary.LittleEndian.PutUint32(data[80:], uint32(len(faces)))
		for i, f := range faces {
			offset := 84 + i*50 + 12
			for _, idx := range f {
				for _, x := range vertices[idx] {
					binary.LittleEndian.PutUint32(data[offset:], math.Float32bits(float32(x)))
					offset += 4
				}
			}
		}
		return data
	}
	var b strings.Builder
	b.WriteString("solid cube\n")
	for _, f := range faces {
		b.WriteString("facet normal 0 0 0\nouter loop\n")
		for _, idx := range f {
			fmt.Fprintf(&b, "vertex %g %g %g\n", vertices[idx][0], vertices[idx][1], vertices[idx][2])
		}
		b.WriteString("endloop\nendfacet\n")
	}
	b.WriteString("endsolid cube\n")
	return []byte(b.String())
}

// TestParseMeshFormats checks ASCII and binary STL from independent closed-solid fixtures.
func TestParseMeshFormats(t *testing.T) {
	cases := []struct {
		name              string
		format            Format
		data              []byte
		volume, dimension float64
	}{{"ascii STL", STL, cubeSTL(false), 1, 10}, {"binary STL", STL, cubeSTL(true), 1, 10}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Parse(t.Context(), tc.format, tc.data, Config{})
			if err != nil {
				t.Fatal(err)
			}
			v, err := strconv.ParseFloat(out.VolumeCM3, 64)
			if err != nil || math.Abs(v-tc.volume) > 1e-9 {
				t.Fatalf("volume %s want %g", out.VolumeCM3, tc.volume)
			}
			for _, d := range out.DimensionsMM {
				x, err := strconv.ParseFloat(d, 64)
				if err != nil || math.Abs(x-tc.dimension) > 1e-9 {
					t.Fatalf("dimensions %+v", out)
				}
			}
			if !out.Watertight || out.Repaired {
				t.Fatalf("a closed cube should pass without repair: %+v", out)
			}
		})
	}
}

// TestSTLRepairKeepsSourceBudget measures a cube with one duplicate facet and checks the original face budget.
func TestSTLRepairKeepsSourceBudget(t *testing.T) {
	data := cubeSTL(true)
	data = append(data, data[84:84+50]...)
	binary.LittleEndian.PutUint32(data[80:], 13)
	original := bytes.Clone(data)
	out, err := Parse(t.Context(), STL, data, Config{MaxTriangles: 13})
	if err != nil || !out.Repaired || !out.Watertight || out.VolumeCM3 != "1" || out.DimensionsMM != [3]string{"10", "10", "10"} || out.Triangles != 13 {
		t.Fatalf("duplicate facet changed source metrics: %+v %v", out, err)
	}
	if out, err = Parse(t.Context(), STL, data, Config{MaxTriangles: 12}); err == nil || out != (Metrics{}) || IsRuntimeUnavailable(err) {
		t.Fatalf("repair bypassed source budget: %+v %v", out, err)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("measurement changed the supplied source bytes")
	}
}

// TestParseRejectsInvalidGeometry prevents open shells, invalid indices and resource-limit bypass from reaching quotations.
func TestParseRejectsInvalidGeometry(t *testing.T) {
	data := cubeSTL(true)
	data = data[:len(data)-50]
	binary.LittleEndian.PutUint32(data[80:], 11)
	for _, tc := range []struct {
		format Format
		data   []byte
		config Config
	}{{STL, data, Config{}}, {STL, cubeSTL(true), Config{MaxTriangles: 1}}, {STL, []byte("solid nan\nvertex NaN 0 0\nvertex 1 0 0\nvertex 0 1 0\n"), Config{}}} {
		if out, err := Parse(t.Context(), tc.format, tc.data, tc.config); err == nil || out != (Metrics{}) || IsRuntimeUnavailable(err) {
			t.Fatalf("invalid %s model must fail without metrics: %+v %v", tc.format, out, err)
		}
	}
	if _, err := Parse(t.Context(), STEP, []byte("ISO-10303-21;"), Config{}); err == nil {
		t.Fatal("invalid STEP must fail closed")
	}
}

// TestParseSTEP verifies both extensions and actual file-unit conversion through the same SDK used for meshes.
func TestParseSTEP(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []Format{STP, STEP} {
		out, err := Parse(t.Context(), format, data, Config{})
		if err != nil {
			t.Fatal(err)
		}
		volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
		if err != nil || math.Abs(volume-1) > 1e-7 || out.UnitAssumed {
			t.Fatalf("invalid STEP metrics: %+v %v", out, err)
		}
	}
	if _, err = Parse(t.Context(), STEP, []byte("ISO-10303-21; DATA; ENDSEC; END-ISO-10303-21;"), Config{}); err == nil || IsRuntimeUnavailable(err) {
		t.Fatalf("invalid STEP not permanently rejected: %v", err)
	}
	centimeter := bytes.ReplaceAll(data, []byte("SI_UNIT(.MILLI.,.METRE.)"), []byte("SI_UNIT(.CENTI.,.METRE.)"))
	out, err := Parse(t.Context(), STEP, centimeter, Config{})
	if err != nil {
		t.Fatal(err)
	}
	volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
	if err != nil || math.Abs(volume-1000) > 1e-5 {
		t.Fatalf("STEP units: %+v %v", out, err)
	}
}

// TestNativeContextBoundaries retains cancellation and file execution deadline classifications without a subprocess.
func TestNativeContextBoundaries(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Parse(ctx, STL, cubeSTL(false), Config{}); !IsRuntimeUnavailable(err) || IsSourceFailure(err) {
		t.Fatalf("cancelled SDK call: %v", err)
	}
	ctx, cancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := Parse(ctx, STL, cubeSTL(false), Config{}); !IsSourceFailure(err) {
		t.Fatalf("expired SDK file budget: %v", err)
	}
}

// TestRetiredFormatsNeverReachSDK rejects removed and unknown formats before the SDK can accept unsupported business formats.
func TestRetiredFormatsNeverReachSDK(t *testing.T) {
	for _, format := range []Format{"obj", "3mf", "matpart", ""} {
		if ValidFormat(string(format)) {
			t.Fatalf("removed format remains active: %q", format)
		}
		if _, err := Parse(t.Context(), format, cubeSTL(false), Config{}); err == nil || IsRuntimeUnavailable(err) {
			t.Fatalf("unsupported format reached the SDK: %q %v", format, err)
		}
	}
}

// TestSDKThinGeometryPrecision traverses the actual SDK boundary, preserving thin SDK source volume without a fixed decimal scale.
func TestSDKThinGeometryPrecision(t *testing.T) {
	for _, tc := range []struct {
		file   string
		format Format
		volume float64
	}{{"thin_box.stl", STL, 2.4000000742264067e-12}} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			out, err := Parse(t.Context(), tc.format, data, Config{})
			if err != nil {
				t.Fatal(err)
			}
			volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
			if err != nil || math.Abs(volume-tc.volume) > tc.volume*1e-12 {
				t.Fatalf("thin source lost volume precision: %+v expected %.17g (%v)", out, tc.volume, err)
			}
		})
	}
}
