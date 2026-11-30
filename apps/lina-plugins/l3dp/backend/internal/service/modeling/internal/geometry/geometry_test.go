// This file verifies real source parsing with a known one-cubic-centimeter closed cube and malformed inputs.

package geometry

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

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
func cubeOBJ() []byte {
	vertices, faces := cube()
	var b strings.Builder
	for _, p := range vertices {
		fmt.Fprintf(&b, "v %g %g %g\n", p[0], p[1], p[2])
	}
	for _, f := range faces {
		fmt.Fprintf(&b, "f %d/1/1 %d/1/1 %d/1/1\n", f[0]-8, f[1]-8, f[2]-8)
	}
	return []byte(b.String())
}
func cube3MF(t *testing.T, transform string) []byte {
	t.Helper()
	vertices, faces := cube()
	var model strings.Builder
	model.WriteString(`<model xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" unit="centimeter"><resources><object id="1" type="model"><mesh><vertices>`)
	for _, p := range vertices {
		fmt.Fprintf(&model, `<vertex x="%g" y="%g" z="%g"/>`, p[0]/10, p[1]/10, p[2]/10)
	}
	model.WriteString(`</vertices><triangles>`)
	for _, f := range faces {
		fmt.Fprintf(&model, `<triangle v1="%d" v2="%d" v3="%d"/>`, f[0], f[1], f[2])
	}
	model.WriteString(`</triangles></mesh></object><object id="2" type="model"><components><component objectid="1"/></components></object></resources><build>`)
	fmt.Fprintf(&model, `<item objectid="2" transform="%s"/></build></model>`, transform)
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	file, err := z.Create("3D/3dmodel.model")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte(model.String())); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

// TestParseMeshFormats checks ASCII/binary STL, negative-index OBJ and component-based3MF with declared unit conversion.
func TestParseMeshFormats(t *testing.T) {
	cases := []struct {
		name              string
		format            Format
		data              []byte
		volume, dimension float64
	}{{"ascii STL", STL, cubeSTL(false), 1, 10}, {"binary STL", STL, cubeSTL(true), 1, 10}, {"OBJ negative indices", OBJ, cubeOBJ(), 1, 10}, {"3MF units/components", ThreeMF, cube3MF(t, "1 0 0 0 1 0 0 0 1 0 0 0"), 1, 10}, {"3MF scaled translated build", ThreeMF, cube3MF(t, "2 0 0 0 2 0 0 0 2 5 6 7"), 8, 20}}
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
			if !out.Watertight {
				t.Fatal("closed solid was not marked watertight")
			}
		})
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
	}{{STL, data, Config{}}, {OBJ, []byte("v 0 0 0\nf 1 2 3\n"), Config{}}, {STL, cubeSTL(true), Config{MaxTriangles: 1}}, {ThreeMF, []byte("not a zip"), Config{}}, {STL, []byte("solid nan\nvertex NaN 0 0\nvertex 1 0 0\nvertex 0 1 0\n"), Config{}}} {
		if _, err := Parse(t.Context(), tc.format, tc.data, tc.config); err == nil {
			t.Fatalf("invalid %s model was accepted", tc.format)
		}
	}
	if _, err := Parse(t.Context(), STEP, []byte("ISO-10303-21;"), Config{}); err == nil {
		t.Fatal("unconfigured STEP must fail closed")
	}
}

// TestParseSTEP verifies both file extensions through a realOCCT-created10mm box fixture when the worker interpreter is available.
func TestParseSTEP(t *testing.T) {
	python := os.Getenv("L3DP_STEP_PYTHON")
	if python == "" {
		t.Skip("set L3DP_STEP_PYTHON to the installed geometry requirements interpreter")
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate fixture")
	}
	plugin := filepath.Clean(filepath.Join(filepath.Dir(source), "../../../../../.."))
	data, err := os.ReadFile(filepath.Join(filepath.Dir(source), "testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []Format{STP, STEP} {
		out, err := Parse(t.Context(), ext, data, Config{STEPCommand: []string{python, filepath.Join(plugin, "geometry", "step_worker.py")}})
		if err != nil {
			t.Fatal(err)
		}
		v, err := strconv.ParseFloat(out.VolumeCM3, 64)
		if err != nil || math.Abs(v-1) > 1e-7 {
			t.Fatalf("STEP volume %+v", out)
		}
		for _, d := range out.DimensionsMM {
			x, err := strconv.ParseFloat(d, 64)
			if err != nil || math.Abs(x-10) > 1e-5 {
				t.Fatalf("STEP dimensions %+v", out)
			}
		}
	}

	if _, err = Parse(t.Context(), STEP, []byte("ISO-10303-21; DATA; ENDSEC; END-ISO-10303-21;"), Config{STEPCommand: []string{python, filepath.Join(plugin, "geometry", "step_worker.py")}}); err == nil || IsRuntimeUnavailable(err) {
		t.Fatalf("malformed STEP must remain a permanent geometry rejection: %+v", err)
	}
	if _, err = Parse(t.Context(), STEP, data, Config{STEPCommand: []string{python, "-S", filepath.Join(plugin, "geometry", "step_worker.py")}}); !IsRuntimeUnavailable(err) {
		t.Fatalf("missing OCCT Python module must be a runtime failure: %+v", err)
	}
	centimeter := bytes.ReplaceAll(data, []byte("SI_UNIT(.MILLI.,.METRE.)"), []byte("SI_UNIT(.CENTI.,.METRE.)"))
	out, err := Parse(t.Context(), STEP, centimeter, Config{STEPCommand: []string{python, filepath.Join(plugin, "geometry", "step_worker.py")}})
	if err != nil {
		t.Fatal(err)
	}
	volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
	if err != nil || math.Abs(volume-1000) > 1e-5 {
		t.Fatalf("STEP centimeter conversion %+v", out)
	}
}
