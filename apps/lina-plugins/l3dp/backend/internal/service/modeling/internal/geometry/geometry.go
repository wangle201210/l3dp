// Package geometry parses closed printable solids into normalized millimeter metrics.
// Native mesh formats are checked for finite coordinates and closed oriented edges;
// STEP is delegated to an explicitly configured OCCT worker, never approximated from text coordinates.
package geometry

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/errors/gerror"
	"math"
	"strconv"
	"strings"
)

// Version identifies the geometry interpretation preserved in model records.
const Version = "l3dp-geometry-v1"

// Format identifies the accepted source file formats, matching the model dictionary whitelist.
type Format string

const (
	STL     Format = "stl"
	OBJ     Format = "obj"
	ThreeMF Format = "3mf"
	STP     Format = "stp"
	STEP    Format = "step"
)

// Metrics describes the actual solid with decimal strings at the monetary-calculation boundary.
type Metrics struct {
	VolumeCM3    string    `json:"volumeCm3"`
	DimensionsMM [3]string `json:"dimensionsMm"`
	Unit         string    `json:"unit"`
	UnitAssumed  bool      `json:"unitAssumed"`
	Watertight   bool      `json:"watertight"`
	Triangles    int       `json:"triangles"`
}

// Config supplies bounded processing and an optional trusted STEP worker command.
type Config struct {
	MaxTriangles int
	STEPCommand  []string
}

// Parse validates a supported source and returns metrics; absent STEP configuration fails closed.
func Parse(ctx context.Context, format Format, data []byte, config Config) (Metrics, error) {
	if config.MaxTriangles <= 0 {
		config.MaxTriangles = 2_000_000
	}
	switch format {
	case STL:
		tris, err := parseSTL(data, config.MaxTriangles)
		if err != nil {
			return Metrics{}, err
		}
		return measure(tris, true)
	case OBJ:
		tris, err := parseOBJ(data, config.MaxTriangles)
		if err != nil {
			return Metrics{}, err
		}
		return measure(tris, true)
	case ThreeMF:
		return parse3MF(data, config.MaxTriangles)
	case STP, STEP:
		return parseSTEP(ctx, data, config.STEPCommand)
	default:
		return Metrics{}, gerror.New("unsupported model format")
	}
}

// ValidFormat checks the exact five-format business whitelist without MIME guesses.
func ValidFormat(v string) bool {
	switch Format(strings.ToLower(v)) {
	case STL, OBJ, ThreeMF, STP, STEP:
		return true
	}
	return false
}

type point [3]float64
type triangle [3]point
type edge struct{ A, B point }

// measure uses the signed tetrahedral volume formula and rejects open or inconsistent shells.
func measure(tris []triangle, assumed bool) (Metrics, error) {
	if len(tris) == 0 {
		return Metrics{}, gerror.New("model contains no triangles")
	}
	var (
		lo                 = point{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi                 = point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		volume, correction float64
		counts             = make(map[edge]int, len(tris)*3)
	)
	for _, tri := range tris {
		for _, v := range tri {
			for axis, x := range v {
				if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > 1e8 {
					return Metrics{}, gerror.New("invalid or excessive model coordinate")
				}
				lo[axis] = min(lo[axis], x)
				hi[axis] = max(hi[axis], x)
			}
		}
		if tri[0] == tri[1] || tri[1] == tri[2] || tri[2] == tri[0] {
			return Metrics{}, gerror.New("degenerate model triangle")
		}
		for i := range 3 {
			counts[edge{tri[i], tri[(i+1)%3]}]++
		}
		a, b, c := tri[0], tri[1], tri[2]
		for axis := range 3 {
			a[axis] -= tris[0][0][axis]
			b[axis] -= tris[0][0][axis]
			c[axis] -= tris[0][0][axis]
		}
		term := (a[0]*(b[1]*c[2]-b[2]*c[1]) + a[1]*(b[2]*c[0]-b[0]*c[2]) + a[2]*(b[0]*c[1]-b[1]*c[0])) / 6
		y := term - correction
		sum := volume + y
		correction = (sum - volume) - y
		volume = sum
	}
	for e, n := range counts {
		if n != 1 || counts[edge{e.B, e.A}] != 1 {
			return Metrics{}, gerror.New("model mesh is open, non-manifold or has inconsistent face orientation")
		}
	}
	volume = math.Abs(volume) / 1000
	if volume <= 0 || math.IsNaN(volume) || math.IsInf(volume, 0) {
		return Metrics{}, gerror.New("model has no finite solid volume")
	}
	out := Metrics{VolumeCM3: decimal(volume), Unit: "mm", UnitAssumed: assumed, Watertight: true, Triangles: len(tris)}
	for i := range 3 {
		d := hi[i] - lo[i]
		if d <= 0 {
			return Metrics{}, gerror.New("model has a zero dimension")
		}
		out.DimensionsMM[i] = decimal(d)
	}
	return out, nil
}

// decimal preserves sufficient geometric precision as a base-ten string, avoiding floating money arithmetic.
func decimal(v float64) string { return strconv.FormatFloat(v, 'f', 12, 64) }

// ValidateMetrics rejects malformed or non-solid output from an external geometry worker.
func ValidateMetrics(raw []byte) (Metrics, error) {
	var out Metrics
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, gerror.Wrap(err, "invalid geometry worker result")
	}
	if out.Unit != "mm" || !out.Watertight {
		return out, gerror.New("worker did not return a closed millimeter solid")
	}
	for _, s := range append([]string{out.VolumeCM3}, out.DimensionsMM[:]...) {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return out, gerror.New("invalid worker geometry metric")
		}
	}
	return out, nil
}
