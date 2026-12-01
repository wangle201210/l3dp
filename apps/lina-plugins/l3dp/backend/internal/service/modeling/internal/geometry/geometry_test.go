// This file verifies real source parsing with a known one-cubic-centimeter closed cube and malformed inputs.

package geometry

import (
	"archive/zip"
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
	relations, err := z.Create("_rels/.rels")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = relations.Write([]byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Target="/3D/3dmodel.model" Id="rel-1" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>`)); err != nil {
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
			out, err := Parse(t.Context(), tc.format, tc.data, Config{WorkerCommand: workerCommand(t)})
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
		if _, err := Parse(t.Context(), tc.format, tc.data, withWorker(t, tc.config)); err == nil {
			t.Fatalf("invalid %s model was accepted", tc.format)
		}
	}
	if _, err := Parse(t.Context(), STEP, []byte("ISO-10303-21;"), Config{}); err == nil {
		t.Fatal("unconfigured STEP must fail closed")
	}
}

// workerCommand reads the explicitly built native SDK worker; it never returns a substitute geometry implementation.
func workerCommand(t *testing.T) []string {
	t.Helper()
	path := os.Getenv("L3DP_GEOMETRY_WORKER")
	if path == "" {
		t.Skip("set L3DP_GEOMETRY_WORKER to the built volume3D worker")
	}
	return []string{path}
}

func withWorker(t *testing.T, config Config) Config {
	config.WorkerCommand = workerCommand(t)
	return config
}

// TestParseSTEP verifies both extensions and actual file-unit conversion through the same SDK used for meshes.
func TestParseSTEP(t *testing.T) {
	command := workerCommand(t)
	data, err := os.ReadFile(filepath.Join("testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []Format{STP, STEP} {
		out, err := Parse(t.Context(), format, data, Config{WorkerCommand: command})
		if err != nil {
			t.Fatal(err)
		}
		volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
		if err != nil || math.Abs(volume-1) > 1e-7 || out.UnitAssumed {
			t.Fatalf("invalid STEP metrics: %+v %v", out, err)
		}
	}
	if _, err = Parse(t.Context(), STEP, []byte("ISO-10303-21; DATA; ENDSEC; END-ISO-10303-21;"), Config{WorkerCommand: command}); err == nil || IsRuntimeUnavailable(err) {
		t.Fatalf("invalid STEP not permanently rejected: %v", err)
	}
	centimeter := bytes.ReplaceAll(data, []byte("SI_UNIT(.MILLI.,.METRE.)"), []byte("SI_UNIT(.CENTI.,.METRE.)"))
	out, err := Parse(t.Context(), STEP, centimeter, Config{WorkerCommand: command})
	if err != nil {
		t.Fatal(err)
	}
	volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
	if err != nil || math.Abs(volume-1000) > 1e-5 {
		t.Fatalf("STEP units: %+v %v", out, err)
	}
}

// TestSDKUnionRegressions proves the previous duplicated-volume and reversed-shell defects use actual SDK union geometry.
func TestSDKUnionRegressions(t *testing.T) {
	for _, test := range []struct {
		file   string
		format Format
		volume float64
		reject bool
	}{
		{"overlap_components.3mf", ThreeMF, 0.015, false},
		{"overlap_build.3mf", ThreeMF, 0.015, false},
		{"reversed_disconnected.obj", OBJ, 0.009, false},
		{"inward_shell.3mf", ThreeMF, 0, true},
	} {
		t.Run(test.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", test.file))
			if err != nil {
				t.Fatal(err)
			}
			out, err := Parse(t.Context(), test.format, data, Config{WorkerCommand: workerCommand(t)})
			if test.reject {
				if err == nil || IsRuntimeUnavailable(err) {
					t.Fatalf("invalid source accepted or retried: %+v %v", out, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			volume, err := strconv.ParseFloat(out.VolumeCM3, 64)
			if err != nil || math.Abs(volume-test.volume) > 1e-9 {
				t.Fatalf("actual union: %+v %v", out, err)
			}
		})
	}
}

// TestWorkerFailureBoundaries rejects absent runtime, deadline and invalid output without supplying guessed model metrics.
func TestWorkerFailureBoundaries(t *testing.T) {
	if _, err := Parse(t.Context(), OBJ, cubeOBJ(), Config{}); !IsRuntimeUnavailable(err) {
		t.Fatalf("missing worker: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Parse(ctx, OBJ, cubeOBJ(), Config{WorkerCommand: workerCommand(t)}); !IsRuntimeUnavailable(err) {
		t.Fatalf("cancelled worker: %v", err)
	}
	ctx, cancel = context.WithTimeout(t.Context(), time.Nanosecond)
	defer cancel()
	if _, err := Parse(ctx, OBJ, cubeOBJ(), Config{WorkerCommand: workerCommand(t)}); !IsRuntimeUnavailable(err) {
		t.Fatalf("deadline worker: %v", err)
	}
}

// TestSDKThinGeometryPrecision traverses the actual worker boundary, preserving thin SDK source volume without a fixed decimal scale.
func TestSDKThinGeometryPrecision(t *testing.T) {
	for _, tc := range []struct {
		file   string
		format Format
		volume float64
	}{{"thin_box.obj", OBJ, 2.4000000000000003e-12}, {"thin_box.stl", STL, 2.4000000742264067e-12}} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			out, err := Parse(t.Context(), tc.format, data, Config{WorkerCommand: workerCommand(t)})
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
