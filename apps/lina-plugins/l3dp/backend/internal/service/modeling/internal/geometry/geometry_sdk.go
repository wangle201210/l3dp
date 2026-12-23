// This file calls the native SDK synchronously and separates invalid input, file execution failures and platform faults.

package geometry

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	volume3d "github.com/wangle201210/volume3D"
)

// errRuntimeUnavailable retains the owner's recoverable platform-failure classification.
var errRuntimeUnavailable = gerror.New("geometry runtime is temporarily unavailable")

// errSourceFailure marks expired file execution or invalid returned measurements for the bounded file retry budget.
var errSourceFailure = gerror.New("source geometry execution failed")

// IsSourceFailure distinguishes file execution failures from platform outages.
func IsSourceFailure(err error) bool { return errors.Is(err, errSourceFailure) }

// IsRuntimeUnavailable identifies failures recoverable without replacing the original model.
func IsRuntimeUnavailable(err error) bool { return errors.Is(err, errRuntimeUnavailable) }

// runtimeFailure preserves the internal diagnostic cause without exposing it to customers.
func runtimeFailure(err error) error {
	return gerror.Wrap(errors.Join(errRuntimeUnavailable, err), "volume3D calculation could not complete")
}

// sourceFailure preserves both the retryable runtime category and the file-specific budget marker.
func sourceFailure(err error) error {
	return runtimeFailure(errors.Join(errSourceFailure, err))
}

// executionContextError preserves the previous deadline classification while treating task cancellation as a platform interruption.
func executionContextError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return sourceFailure(err)
	}
	return runtimeFailure(err)
}

// cadSetupFailure recognizes only the four pre-open failures in the pinned volume3D SDK.
// That SDK wraps them and genuine file errors with the same ErrInvalidGeometry.
// Match the structured CAD error and exact native operation, never user input.
func cadSetupFailure(err error) bool {
	var sdk *volume3d.Error
	if !errors.As(err, &sdk) || sdk.Format != volume3d.FormatSTEP || sdk.Op != "geometry" {
		return false
	}
	native, ok := sdk.Err.(interface{ Unwrap() []error })
	if !ok {
		return false
	}
	causes := native.Unwrap()
	if len(causes) != 2 || !errors.Is(causes[0], volume3d.ErrInvalidGeometry) {
		return false
	}
	op, code, _ := strings.Cut(causes[1].Error(), ": ")
	switch op {
	case "gmshInitialize", "set terminal", "set CAD Boolean unbinding", "set STEP unit":
		_, parseErr := strconv.Atoi(code)
		return parseErr == nil
	}
	return false
}

// parseNative takes its calculator per call for deterministic fault tests; production always passes the actual pinned SDK.
// It never detaches a native calculation into a goroutine when the deadline expires.
func parseNative(ctx context.Context, format Format, data []byte, config Config, calculate func([]byte, volume3d.Options) (volume3d.Result, error)) (Metrics, error) {
	if err := ctx.Err(); err != nil {
		return Metrics{}, executionContextError(err)
	}
	// A binary STL has an 80-byte header, a uint32 count and 50 bytes per
	// facet. Trust the count only on an exact length match, as the SDK does.
	// Keep the post-check below for ASCII STL and all other input formats.
	if format == STL && len(data) >= 84 {
		faces := uint64(binary.LittleEndian.Uint32(data[80:84]))
		if 84+50*faces == uint64(len(data)) && faces > uint64(config.MaxTriangles) {
			return Metrics{}, gerror.New("source triangle budget exceeded")
		}
	}
	fastCAD := (format == STP || format == STEP) && !config.StrictCAD
	result, err := calculate(data, volume3d.Options{
		Format: volume3d.Format(format), Unit: volume3d.UnitMillimeter, MaxBytes: 100 * 1024 * 1024,
		RepairSTL:   format == STL,
		FastSTL:     format == STL && !config.StrictSTL,
		EstimateSTL: format == STL && !config.StrictSTL,
		FastCAD:     fastCAD,
	})
	if err != nil && cadSetupFailure(err) {
		return Metrics{}, runtimeFailure(err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Metrics{}, executionContextError(ctxErr)
	}
	if err != nil {
		if errors.Is(err, volume3d.ErrInvalidData) || errors.Is(err, volume3d.ErrInvalidGeometry) || errors.Is(err, volume3d.ErrInputTooLarge) || errors.Is(err, volume3d.ErrHashMismatch) {
			return Metrics{}, gerror.New("volume3D rejected invalid source geometry")
		}
		return Metrics{}, runtimeFailure(err)
	}
	if result.Triangles > config.MaxTriangles {
		return Metrics{}, gerror.New("source triangle budget exceeded")
	}
	estimated := result.Backend == volume3d.BackendEstimatedVolume
	expectedBackend := volume3d.BackendManifold
	if format == STP || format == STEP {
		expectedBackend = volume3d.BackendOpenCASCADE
	} else if format == STL && !config.StrictSTL && !result.Repaired {
		if estimated && result.Triangles >= 4 {
			expectedBackend = volume3d.BackendEstimatedVolume
		} else if result.Backend == volume3d.BackendSignedVolume {
			expectedBackend = volume3d.BackendSignedVolume
		}
	}
	if result.Backend != expectedBackend {
		return Metrics{}, runtimeFailure(gerror.New("geometry SDK returned an unexpected backend"))
	}
	if result.Triangles < 0 {
		return Metrics{}, sourceFailure(gerror.New("geometry SDK returned an invalid triangle count"))
	}
	for _, value := range [4]float64{result.VolumeCM3, result.DimensionsMM[0], result.DimensionsMM[1], result.DimensionsMM[2]} {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return Metrics{}, sourceFailure(gerror.New("geometry SDK returned an invalid measurement"))
		}
	}
	out := Metrics{
		VolumeCM3: decimal(result.VolumeCM3), Unit: "mm", UnitAssumed: format == STL,
		Watertight: !estimated, Estimated: estimated, Triangles: result.Triangles, Repaired: result.Repaired,
		Fast: fastCAD || result.Backend == volume3d.BackendSignedVolume,
	}
	for i, value := range result.DimensionsMM {
		out.DimensionsMM[i] = decimal(value)
	}
	return out, nil
}

// decimal preserves exact floating-point round trips at the decimal pricing boundary, including very thin solids.
func decimal(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
