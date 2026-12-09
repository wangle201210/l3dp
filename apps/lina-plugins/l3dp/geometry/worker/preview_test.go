//go:build ignore

// These tests exercise the actual public Gmsh preview conversion and verify source provenance, millimeter coordinates and bounded failures.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	volume3d "github.com/wangle201210/volume3D"
)

// previewOversizedReader supplies an untrusted large source without allocating it in the test process.
type previewOversizedReader struct{}

func (previewOversizedReader) Read(data []byte) (int, error) {
	clear(data)
	return len(data), nil
}

// TestPreviewSourceBudget rejects oversized stdin before any native conversion or stdout output.
func TestPreviewSourceBudget(t *testing.T) {
	var output, diagnostic bytes.Buffer
	reader := io.LimitReader(previewOversizedReader{}, maxPreviewSourceBytes+1)
	if exit := executePreview(reader, &output, &diagnostic, volume3d.FormatSTEP, maxPreviewTriangles); exit != 4 || output.Len() != 0 {
		t.Fatalf("oversized source was converted or emitted: exit=%d bytes=%d diagnostic=%s", exit, output.Len(), diagnostic.String())
	}
}

// TestCADPreviewUsesPublicGmsh verifies the same original CAD in mm/cm, both STEP names and a real curved sample.
func TestCADPreviewUsesPublicGmsh(t *testing.T) {
	root := os.Getenv("L3DP_VOLUME3D_SDK")
	if root == "" {
		t.Fatal("the builder must supply its pinned SDK fixture directory")
	}
	for _, test := range []struct {
		name       string
		format     volume3d.Format
		centimeter bool
	}{
		{"testdata/samples/red_cube_blue_cylinder.step", volume3d.FormatSTEP, false},
		{"testdata/samples/red_cube_blue_cylinder.step", volume3d.FormatSTP, false},
		{"testdata/regression/fixtures/overlap.step", volume3d.FormatSTEP, false},
		{"testdata/regression/fixtures/overlap.step", volume3d.FormatSTEP, true},
	} {
		t.Run(string(test.format)+test.name+map[bool]string{true: "-cm", false: "-mm"}[test.centimeter], func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, test.name))
			if err != nil {
				t.Fatal(err)
			}
			if test.centimeter {
				converted := bytes.ReplaceAll(data, []byte("SI_UNIT(.MILLI.,.METRE.)"), []byte("SI_UNIT(.CENTI.,.METRE.)"))
				if bytes.Equal(converted, data) {
					t.Fatal("fixture lacks its known millimeter unit declaration")
				}
				data = converted
			}
			var output, diagnostic bytes.Buffer
			if exit := executePreview(bytes.NewReader(data), &output, &diagnostic, test.format, maxPreviewTriangles); exit != 0 {
				t.Fatalf("CAD preview failed exit=%d diagnostic=%s", exit, diagnostic.String())
			}
			if err := validatePreviewSTL(output.Bytes(), maxPreviewTriangles); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(data)
			if string(output.Bytes()[:16]) != previewHeader || string(output.Bytes()[16:80]) != hex.EncodeToString(digest[:]) {
				t.Fatal("preview did not identify the actual original source")
			}
			bounds := previewBounds(output.Bytes())
			if test.centimeter {
				var original bytes.Buffer
				mm, err := os.ReadFile(filepath.Join(root, test.name))
				if err != nil {
					t.Fatal(err)
				}
				if exit := executePreview(bytes.NewReader(mm), &original, &diagnostic, test.format, maxPreviewTriangles); exit != 0 {
					t.Fatal("original mm preview failed")
				}
				mmBounds := previewBounds(original.Bytes())
				for axis := range 3 {
					if math.Abs((bounds[axis+3]-bounds[axis])-10*(mmBounds[axis+3]-mmBounds[axis])) > 0.01 {
						t.Fatalf("CAD units were not normalized to millimeters: mm=%v cm=%v", mmBounds, bounds)
					}
				}
			}
		})
	}
}

// previewBounds reads only the binary triangle vertices, independently from any SDK metrics or CAD metadata.
func previewBounds(data []byte) [6]float64 {
	bounds := [6]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	triangles := int(binary.LittleEndian.Uint32(data[80:84]))
	for triangle := range triangles {
		for vertex := range 3 {
			for axis := range 3 {
				start := 84 + 50*triangle + 12 + vertex*12 + axis*4
				value := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[start : start+4])))
				bounds[axis] = min(bounds[axis], value)
				bounds[axis+3] = max(bounds[axis+3], value)
			}
		}
	}
	return bounds
}

// TestCADPreviewRejectsUnsafeOrOversizedResults never emits partial mesh data for rejected input or a tiny trusted triangle budget.
func TestCADPreviewRejectsUnsafeOrOversizedResults(t *testing.T) {
	root := os.Getenv("L3DP_VOLUME3D_SDK")
	data, err := os.ReadFile(filepath.Join(root, "testdata/samples/red_cube_blue_cylinder.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		data      []byte
		format    volume3d.Format
		triangles int
		exit      int
	}{
		{"invalid-step", []byte("not CAD; Include /etc/passwd;"), volume3d.FormatSTEP, maxPreviewTriangles, 2},
		{"not-a-script", []byte("SetFactory(\"OpenCASCADE\"); Box(1)={0,0,0,1,1,1};"), volume3d.FormatSTEP, maxPreviewTriangles, 2},
		{"unsupported-format", data, volume3d.Format("obj"), maxPreviewTriangles, 2},
		{"triangle-budget", data, volume3d.FormatSTEP, 1, 4},
		{"invalid-budget", data, volume3d.FormatSTEP, 0, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output, diagnostic bytes.Buffer
			if exit := executePreview(bytes.NewReader(test.data), &output, &diagnostic, test.format, test.triangles); exit != test.exit || output.Len() != 0 {
				t.Fatalf("rejected preview emitted bytes: exit=%d output=%d diagnostic=%s", exit, output.Len(), diagnostic.String())
			}
		})
	}
}

// TestPreviewSTLValidation catches corrupt native output without requiring another expensive model or native run.
func TestPreviewSTLValidation(t *testing.T) {
	valid := make([]byte, 134)
	binary.LittleEndian.PutUint32(valid[80:84], 1)
	if err := validatePreviewSTL(valid, 1); err != nil {
		t.Fatal(err)
	}
	for _, test := range []string{"truncated", "count-mismatch", "nan", "infinity"} {
		t.Run(test, func(t *testing.T) {
			data := bytes.Clone(valid)
			switch test {
			case "truncated":
				data = data[:83]
			case "count-mismatch":
				binary.LittleEndian.PutUint32(data[80:84], 2)
			case "nan":
				binary.LittleEndian.PutUint32(data[96:100], math.Float32bits(float32(math.NaN())))
			case "infinity":
				binary.LittleEndian.PutUint32(data[96:100], math.Float32bits(float32(math.Inf(1))))
			}
			if validatePreviewSTL(data, maxPreviewTriangles) == nil {
				t.Fatal("invalid preview accepted")
			}
		})
	}
}
