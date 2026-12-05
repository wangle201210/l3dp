// This file checks bounded binary CAD preview provenance and rejects malformed worker representations before they reach browser loaders.

package geometry

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// previewTriangleFixture is a protocol fixture only; real Gmsh-derived STEP shape checks are run against the separately built trusted worker.
func previewTriangleFixture() []byte {
	data := make([]byte, 84+50)
	copy(data, previewHeaderPrefix+strings.Repeat("a", 64))
	binary.LittleEndian.PutUint32(data[80:84], 1)
	for i, value := range []float32{0, 0, 1, 0, 0, 0, 10, 0, 0, 0, 10, 0} {
		binary.LittleEndian.PutUint32(data[84+i*4:], math.Float32bits(value))
	}
	return data
}

// TestCADPreviewActualWorker compares the real preview mesh bounds with the pinned SDK's independent measured dimensions.
func TestCADPreviewActualWorker(t *testing.T) {
	worker := os.Getenv("L3DP_PREVIEW_WORKER")
	if worker == "" {
		t.Skip("set L3DP_PREVIEW_WORKER to a freshly built trusted preview worker")
	}
	data, err := os.ReadFile("testdata/cube.step")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	config := Config{WorkerCommand: []string{worker}, MaxTriangles: 2_000_000}
	measured, err := Parse(ctx, STEP, data, config)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := PreviewSTL(ctx, STEP, data, config)
	if err != nil {
		t.Fatal(err)
	}
	lower, upper := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for triangle := 84; triangle < len(mesh); triangle += 50 {
		for vertex := range 3 {
			for axis := range 3 {
				offset := triangle + 12 + vertex*12 + axis*4
				coordinate := float64(math.Float32frombits(binary.LittleEndian.Uint32(mesh[offset : offset+4])))
				lower[axis], upper[axis] = min(lower[axis], coordinate), max(upper[axis], coordinate)
			}
		}
	}
	for axis := range 3 {
		expected, err := strconv.ParseFloat(measured.DimensionsMM[axis], 64)
		if err != nil || math.Abs(upper[axis]-lower[axis]-expected) > 0.001 {
			t.Fatalf("preview does not represent the actual millimeter source: axis=%d mesh=%g metrics=%s err=%v", axis, upper[axis]-lower[axis], measured.DimensionsMM[axis], err)
		}
	}
	if triangles := binary.LittleEndian.Uint32(mesh[80:84]); triangles == 0 || triangles > previewMaxTriangles {
		t.Fatalf("real CAD preview violates its mesh budget: %d", triangles)
	}
}

// TestCADPreviewSTLValidation accepts a finite matching-source triangle and rejects malformed, empty, over-budget and wrong-source output.
func TestCADPreviewSTLValidation(t *testing.T) {
	for _, scenario := range []string{"valid", "wrong-source", "truncated", "empty", "too-many", "nan", "infinity"} {
		t.Run(scenario, func(t *testing.T) {
			data := previewTriangleFixture()
			switch scenario {
			case "wrong-source":
				data[20] = 'b'
			case "truncated":
				data = data[:len(data)-1]
			case "empty":
				data = data[:84]
				binary.LittleEndian.PutUint32(data[80:84], 0)
			case "too-many":
				binary.LittleEndian.PutUint32(data[80:84], previewMaxTriangles+1)
			case "nan":
				binary.LittleEndian.PutUint32(data[100:104], math.Float32bits(float32(math.NaN())))
			case "infinity":
				binary.LittleEndian.PutUint32(data[100:104], math.Float32bits(float32(math.Inf(1))))
			}
			err := validatePreviewSTL(data, strings.Repeat("a", 64))
			if scenario == "valid" && err != nil {
				t.Fatal(err)
			}
			if scenario == "too-many" && !IsPreviewLimit(err) {
				t.Fatalf("preview triangle limit not classified: %v", err)
			}
			if scenario != "valid" && err == nil {
				t.Fatalf("invalid CAD preview accepted: %s", scenario)
			}
		})
	}
}

// TestCADPreviewOutputBudget ensures the parent independently refuses oversized worker bytes even before STL decoding.
func TestCADPreviewOutputBudget(t *testing.T) {
	var output previewOutput
	if _, err := output.Write(make([]byte, previewMaxBytes+1)); !IsPreviewLimit(err) || !output.exceeded || output.Len() != 0 {
		t.Fatal("preview output budget did not stop the untrusted worker stream")
	}
}
