// Package geometry normalizes measurements from the pinned in-process volume3D SDK.
// Native calculations remain synchronous: callers keep their concurrency permit until the SDK returns.
package geometry

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	volume3d "github.com/wangle201210/volume3D"
)

// Version identifies the SDK and measurement policy recorded in immutable order snapshots.
const Version = "volume3d-8890112-v2"

// EstimateVersion distinguishes bounded STL estimates from measurements of closed solids.
const EstimateVersion = Version + EstimateSuffix

// EstimateSuffix identifies persisted estimates across SDK upgrades.
const EstimateSuffix = "-estimate"

// Format is the confirmed three-extension source whitelist; both STEP names use the same actual CAD kernel.
type Format string

const (
	STL  Format = "stl"
	STP  Format = "stp"
	STEP Format = "step"
)

// Metrics is the private base_metrics snapshot. Estimated volumes are never marked as a closed
// solid, while dimensions and triangle count always describe the original source.
type Metrics struct {
	VolumeCM3    string    `json:"volumeCm3"`
	DimensionsMM [3]string `json:"dimensionsMm"`
	Unit         string    `json:"unit"`
	UnitAssumed  bool      `json:"unitAssumed"`
	Estimated    bool      `json:"estimated,omitempty"`
	Watertight   bool      `json:"watertight"`
	Triangles    int       `json:"triangles"`
	Repaired     bool      `json:"repaired,omitempty"`
	// Fast records whether the SDK used signed STL volume or unmerged CAD volumes.
	Fast bool `json:"-"`
}

// Config contains deployment-owned mesh resource limits.
type Config struct {
	MaxTriangles int
	StrictSTL    bool
	StrictCAD    bool
}

// Parse measures one bounded source with the same SDK for all three formats.
// Native calls cannot be interrupted; expired results are discarded after calculation, before the caller releases its permit.
func Parse(ctx context.Context, format Format, data []byte, config Config) (Metrics, error) {
	format = Format(strings.ToLower(string(format)))
	if !ValidFormat(string(format)) || len(data) == 0 || int64(len(data)) > 100*1024*1024 {
		return Metrics{}, gerror.New("invalid model source or format")
	}
	if config.MaxTriangles <= 0 {
		config.MaxTriangles = 2_000_000
	}
	return parseNative(ctx, format, data, config, volume3d.Calculate)
}

// ValidFormat checks the exact file whitelist without MIME guessing or aliasing proprietary formats.
func ValidFormat(value string) bool {
	switch Format(strings.ToLower(value)) {
	case STL, STP, STEP:
		return true
	default:
		return false
	}
}
