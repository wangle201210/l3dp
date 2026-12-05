// Package geometry exposes verified normalized metrics from one trusted volume3D SDK worker for every model format.
// The host never loads native geometry libraries, interprets uploaded coordinates or substitutes a second parsing backend.
package geometry

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// Version pins the SDK revision and worker protocol recorded in immutable order snapshots.
const Version = "volume3d-1d2c2dc-v1"

// Format is the confirmed five-extension source whitelist; both STEP names use the same actual CAD kernel.
type Format string

const (
	STL     Format = "stl"
	OBJ     Format = "obj"
	ThreeMF Format = "3mf"
	STP     Format = "stp"
	STEP    Format = "step"
)

// Metrics keeps exact decimal strings at the monetary boundary and excludes private executable paths.
type Metrics struct {
	VolumeCM3    string    `json:"volumeCm3"`
	DimensionsMM [3]string `json:"dimensionsMm"`
	Unit         string    `json:"unit"`
	UnitAssumed  bool      `json:"unitAssumed"`
	Watertight   bool      `json:"watertight"`
	Triangles    int       `json:"triangles"`
}

// Config contains only deployment-owned resource limits and the trusted worker executable/arguments.
type Config struct {
	MaxTriangles  int
	WorkerCommand []string
}

// Parse calls the same SDK worker for all five formats; a missing worker is recoverable infrastructure failure, never fake geometry.
func Parse(ctx context.Context, format Format, data []byte, config Config) (Metrics, error) {
	format = Format(strings.ToLower(string(format)))
	if !ValidFormat(string(format)) || len(data) == 0 || int64(len(data)) > 500*1024*1024 {
		return Metrics{}, gerror.New("invalid model source or format")
	}
	if config.MaxTriangles <= 0 {
		config.MaxTriangles = 2_000_000
	}
	return parseWorker(ctx, format, data, config)
}

// PreviewSTL renders only STEP/STP through the trusted worker without calculating or replacing commercial metrics.
func PreviewSTL(ctx context.Context, format Format, data []byte, config Config) ([]byte, error) {
	if (format != STEP && format != STP) || len(data) == 0 || int64(len(data)) > 500*1024*1024 {
		return nil, gerror.New("invalid CAD preview source or format")
	}
	return previewWorker(ctx, format, data, config)
}

// ValidFormat checks the exact file whitelist without MIME guessing or aliasing proprietary formats.
func ValidFormat(value string) bool {
	switch Format(strings.ToLower(value)) {
	case STL, OBJ, ThreeMF, STP, STEP:
		return true
	default:
		return false
	}
}

// ValidateMetrics rejects malformed worker data independently from the SDK's own closed-solid validation.
func ValidateMetrics(raw []byte) (Metrics, error) {
	var out Metrics
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, gerror.Wrap(err, "invalid geometry worker result")
	}
	if out.Unit != "mm" || !out.Watertight || out.Triangles < 0 {
		return out, gerror.New("worker did not return a closed millimeter solid")
	}
	for _, value := range append([]string{out.VolumeCM3}, out.DimensionsMM[:]...) {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || parsed <= 0 || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return out, gerror.New("invalid worker geometry metric")
		}
	}
	return out, nil
}
