//go:build ignore

// This executable delegates measurements to the pinned volume3D SDK and offers a separate bounded CAD display mode using public Gmsh APIs.
// It is a trusted, startup-configured process; uploaded bytes are data, and native libraries never enter the host process.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"

	volume3d "github.com/wangle201210/volume3D"
)

// sdkRevision pins the geometry semantics that callers preserve with their immutable pricing snapshots.
const sdkRevision = "1d2c2dca9428f5e5bd666c632c6aeca4b36e1308"

// maxSourceBytes mirrors the confirmed 100 MiB single-file upload ceiling; the separate 500 MiB order budget stays host-owned.
const maxSourceBytes int64 = 100 * 1024 * 1024

// metrics is the measurement-mode JSON output, including kernel and source hash; preview mode has an independent binary STL contract.
type metrics struct {
	VolumeCM3    string    `json:"volumeCm3"`
	DimensionsMM [3]string `json:"dimensionsMm"`
	Unit         string    `json:"unit"`
	UnitAssumed  bool      `json:"unitAssumed"`
	Watertight   bool      `json:"watertight"`
	Triangles    int       `json:"triangles"`
	Backend      string    `json:"backend"`
	SDKRevision  string    `json:"sdkRevision"`
	SHA256       string    `json:"sha256"`
}

// main preserves measurement exit codes 2/3 and adds preview resource refusal 4; no error emits a volume or display mesh.
func main() {
	format := flag.String("format", "", "Source format: stl, stp or step")
	triangles := flag.Int("max-triangles", 2_000_000, "Maximum resulting mesh triangles")
	preview := flag.Bool("preview", false, "Render a bounded STEP/STP binary STL preview in millimeters; does not calculate quotation metrics")
	flag.Parse()
	var exit int
	if *preview {
		exit = executePreview(os.Stdin, os.Stdout, os.Stderr, volume3d.Format(*format), *triangles)
	} else {
		exit = execute(os.Stdin, os.Stdout, os.Stderr, volume3d.Format(*format), *triangles)
	}
	if exit != 0 {
		os.Exit(exit)
	}
}

// execute performs one actual SDK calculation with explicit millimeter assumptions for unitless STL.
func execute(input io.Reader, output, diagnostic io.Writer, format volume3d.Format, maxTriangles int) int {
	if format != volume3d.FormatSTL && format != volume3d.FormatSTP && format != volume3d.FormatSTEP {
		return failure(diagnostic, "source format is not supported by this printing service", 2)
	}
	if maxTriangles <= 0 {
		return failure(diagnostic, "invalid trusted worker triangle budget", 3)
	}
	result, err := volume3d.CalculateReader(input, volume3d.Options{Format: format, Unit: volume3d.UnitMillimeter, MaxBytes: maxSourceBytes})
	if err != nil {
		if errors.Is(err, volume3d.ErrInvalidData) || errors.Is(err, volume3d.ErrInvalidGeometry) || errors.Is(err, volume3d.ErrInputTooLarge) || errors.Is(err, volume3d.ErrHashMismatch) {
			return failure(diagnostic, "source geometry was rejected by volume3D", 2)
		}
		return failure(diagnostic, "volume3D runtime could not complete calculation", 3)
	}
	if result.Triangles > maxTriangles {
		return failure(diagnostic, "source triangle budget exceeded", 2)
	}
	values := []float64{result.VolumeCM3, result.DimensionsMM[0], result.DimensionsMM[1], result.DimensionsMM[2]}
	for _, value := range values {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return failure(diagnostic, "volume3D returned invalid metrics", 3)
		}
	}
	out := metrics{VolumeCM3: decimal(result.VolumeCM3), Unit: "mm", UnitAssumed: result.Format == volume3d.FormatSTL, Watertight: true, Triangles: result.Triangles, Backend: string(result.Backend), SDKRevision: sdkRevision, SHA256: result.SHA256}
	for i, value := range result.DimensionsMM {
		out.DimensionsMM[i] = decimal(value)
	}
	if err := json.NewEncoder(output).Encode(out); err != nil {
		return failure(diagnostic, "write geometry worker result failed", 3)
	}
	return 0
}

// decimal preserves geometric precision at the exact-decimal pricing boundary without floating-point money calculations.
func decimal(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

// failure never emits source data, secret storage paths or guessed geometry to the host.
func failure(w io.Writer, message string, code int) int {
	if _, err := fmt.Fprintln(w, message); err != nil {
		return 3
	}
	return code
}
