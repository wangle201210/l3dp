// This file checks synchronous native execution, failure categories and exact decimal projection without global SDK hooks.

package geometry

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	volume3d "github.com/wangle201210/volume3D"
)

// measuredCube is an independent expected result used only for SDK boundary fault injection.
func measuredCube() volume3d.Result {
	return volume3d.Result{Format: volume3d.FormatSTL, Backend: volume3d.BackendManifold, VolumeCM3: 1, DimensionsMM: [3]float64{10, 10, 10}, Triangles: 12}
}

// TestNativeCallKeepsSourceAndUnit verifies direct byte access and restricts mesh repair to STL.
func TestNativeCallKeepsSourceAndUnit(t *testing.T) {
	for _, format := range []Format{STL, STP, STEP} {
		data := cubeSTL(true)
		out, err := parseNative(t.Context(), format, data, Config{MaxTriangles: 100}, func(input []byte, options volume3d.Options) (volume3d.Result, error) {
			if &input[0] != &data[0] || options.Format != volume3d.Format(format) || options.Unit != volume3d.UnitMillimeter || options.MaxBytes != 100*1024*1024 || options.RepairSTL != (format == STL) || options.FastSTL != (format == STL) || options.EstimateSTL != (format == STL) || options.FastCAD != (format != STL) {
				t.Fatalf("source or options changed for %s: %+v", format, options)
			}
			result := measuredCube()
			if format != STL {
				result.Format, result.Backend, result.Triangles = volume3d.FormatSTEP, volume3d.BackendOpenCASCADE, 0
			}
			return result, nil
		})
		if err != nil || out.VolumeCM3 != "1" || out.DimensionsMM != [3]string{"10", "10", "10"} || out.UnitAssumed != (format == STL) || !out.Watertight || out.Repaired {
			t.Fatalf("native projection changed for %s: %+v %v", format, out, err)
		}
	}
}

// TestNativeCancellationWaitsForCalculation prevents deadline handling from leaking background native work.
func TestNativeCancellationWaitsForCalculation(t *testing.T) {
	var (
		ctx, cancel = context.WithCancel(t.Context())
		started     = make(chan struct{})
		release     = make(chan struct{})
		done        = make(chan error, 1)
		once        sync.Once
	)
	t.Cleanup(cancel)
	t.Cleanup(func() { once.Do(func() { close(release) }) })
	go func() {
		out, err := parseNative(ctx, STL, cubeSTL(true), Config{MaxTriangles: 100}, func([]byte, volume3d.Options) (volume3d.Result, error) {
			close(started)
			<-release
			return measuredCube(), nil
		})
		if out != (Metrics{}) {
			done <- errors.New("cancelled native result was published")
			return
		}
		done <- err
	}()
	<-started
	cancel()
	select {
	case <-done:
		t.Fatal("native calculation was detached while still running")
	default:
	}
	once.Do(func() { close(release) })
	if err := <-done; !errors.Is(err, context.Canceled) || !IsRuntimeUnavailable(err) || IsSourceFailure(err) {
		t.Fatalf("cancelled task consumed the file budget: %v", err)
	}
}

// TestNativeDeadlineRejectsLateMeasurements proves a successful result cannot outlive its file budget.
func TestNativeDeadlineRejectsLateMeasurements(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	out, err := parseNative(ctx, STL, cubeSTL(true), Config{MaxTriangles: 100}, func([]byte, volume3d.Options) (volume3d.Result, error) {
		<-ctx.Done()
		return measuredCube(), nil
	})
	if out != (Metrics{}) || !IsSourceFailure(err) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired native result was accepted: %+v %v", out, err)
	}
}

// TestCADSetupFailure reproduces calculateCAD's wrapping of errors before and after gmshOpen.
func TestCADSetupFailure(t *testing.T) {
	for _, op := range []string{"gmshInitialize", "set terminal", "set CAD Boolean unbinding", "set STEP unit", "gmshOpen", "get CAD solids"} {
		t.Run(op, func(t *testing.T) {
			for _, format := range []Format{STP, STEP} {
				_, err := parseNative(t.Context(), format, nil, Config{}, func([]byte, volume3d.Options) (volume3d.Result, error) {
					native := fmt.Errorf("%s: %d", op, 1)
					return volume3d.Result{}, &volume3d.Error{Op: "geometry", Format: volume3d.FormatSTEP, Err: fmt.Errorf("%w: %w", volume3d.ErrInvalidGeometry, native)}
				})
				setup := op != "gmshOpen" && op != "get CAD solids"
				if err == nil || IsRuntimeUnavailable(err) != setup || IsSourceFailure(err) {
					t.Fatalf("unexpected %s category for %s: %v", format, op, err)
				}
			}
		})
	}
}

// TestNativeFailureCategories keeps invalid sources final, platform failures retryable and invalid measurements file-bounded.
func TestNativeFailureCategories(t *testing.T) {
	for _, tc := range []struct {
		name             string
		result           volume3d.Result
		err              error
		platform, source bool
	}{
		{"invalid geometry", measuredCube(), volume3d.ErrInvalidGeometry, false, false},
		{"platform failure", measuredCube(), errors.New("native runtime failure"), true, false},
		{"wrong backend", volume3d.Result{Backend: volume3d.BackendOpenCASCADE}, nil, true, false},
		{"invalid measurement", volume3d.Result{Backend: volume3d.BackendManifold, VolumeCM3: math.NaN()}, nil, true, true},
		{"negative triangle count", volume3d.Result{Backend: volume3d.BackendManifold, Triangles: -1}, nil, true, true},
		{"triangle budget", measuredCube(), nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := Config{MaxTriangles: 100}
			if tc.name == "triangle budget" {
				config.MaxTriangles = 1
			}
			out, err := parseNative(t.Context(), STL, cubeSTL(true), config, func([]byte, volume3d.Options) (volume3d.Result, error) { return tc.result, tc.err })
			if err == nil || out != (Metrics{}) || IsRuntimeUnavailable(err) != tc.platform || IsSourceFailure(err) != tc.source {
				t.Fatalf("failure misclassified: %+v %v", out, err)
			}
		})
	}
}

// TestDecimalPreservesPositiveMetrics retains all original worker decimal precision without an output protocol.
func TestDecimalPreservesPositiveMetrics(t *testing.T) {
	for _, value := range []float64{math.SmallestNonzeroFloat64, 1e-30, 2.4e-12, 1.25, 1e30} {
		encoded := decimal(value)
		decoded, err := strconv.ParseFloat(encoded, 64)
		if err != nil || decoded != value || decoded <= 0 || strings.ContainsAny(encoded, "eE") {
			t.Fatalf("geometry decimal lost precision: %g => %q (%v)", value, encoded, err)
		}
	}
}

// TestBinarySourceBudgetBeforeSDK checks the source count before expensive native work.
// An ambiguous header must still reach the decoder, as it may belong to ASCII STL.
func TestBinarySourceBudgetBeforeSDK(t *testing.T) {
	data := cubeSTL(true)
	malformed := append([]byte(nil), data...)
	binary.LittleEndian.PutUint32(malformed[80:], ^uint32(0))
	for _, tc := range []struct {
		name         string
		data         []byte
		budget       int
		strict, call bool
	}{
		{"fast over", data, 11, false, false},
		{"strict over", data, 11, true, false},
		{"exact", data, 12, false, true},
		{"mismatched length", malformed, 12, false, true},
		{"ASCII", cubeSTL(false), 12, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			_, err := parseNative(t.Context(), STL, tc.data, Config{MaxTriangles: tc.budget, StrictSTL: tc.strict}, func([]byte, volume3d.Options) (volume3d.Result, error) {
				called = true
				return measuredCube(), nil
			})
			if called != tc.call || (err == nil) != tc.call || IsRuntimeUnavailable(err) || IsSourceFailure(err) {
				t.Fatalf("called=%t err=%v", called, err)
			}
		})
	}
}
