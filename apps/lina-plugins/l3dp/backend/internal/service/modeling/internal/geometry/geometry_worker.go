// This file enforces the single SDK worker's deadline, bounded output, explicit source rejection and revision/hash provenance.

package geometry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"

	"github.com/gogf/gf/v2/errors/gerror"
)

// errRuntimeUnavailable separates trusted worker/configuration failures from invalid uploaded geometry.
var errRuntimeUnavailable = gerror.New("geometry runtime is temporarily unavailable")

// errSourceFailure identifies a bounded execution failure rather than a missing or broken platform dependency.
var errSourceFailure = gerror.New("source geometry execution failed")

// IsSourceFailure marks timeouts, signal termination and malformed measured output for the file-specific retry budget.
func IsSourceFailure(err error) bool { return errors.Is(err, errSourceFailure) }

// IsRuntimeUnavailable marks failures that can recover without replacing the original model.
func IsRuntimeUnavailable(err error) bool { return errors.Is(err, errRuntimeUnavailable) }

// runtimeFailure keeps diagnostic causes internal while offering the owner one stable retry classification.
func runtimeFailure(err error) error {
	return gerror.Wrap(errors.Join(errRuntimeUnavailable, err), "volume3D worker operation could not complete")
}

// sourceFailure preserves the retryable runtime category while distinguishing the file's execution budget.
func sourceFailure(err error) error {
	return runtimeFailure(errors.Join(errSourceFailure, err))
}

// parseWorker never constructs executable arguments from uploaded source content or shell text.
func parseWorker(ctx context.Context, format Format, data []byte, config Config) (Metrics, error) {
	if len(config.WorkerCommand) == 0 {
		return Metrics{}, runtimeFailure(gerror.New("volume3D worker is not configured"))
	}
	arguments := append([]string(nil), config.WorkerCommand[1:]...)
	arguments = append(arguments, "--format="+string(format), "--max-triangles="+strconv.Itoa(config.MaxTriangles))
	var output, diagnostic boundedOutput
	command := exec.CommandContext(ctx, config.WorkerCommand[0], arguments...)
	command.Stdin = bytes.NewReader(data)
	command.Stdout, command.Stderr = &output, &diagnostic
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return Metrics{}, sourceFailure(ctx.Err())
			}
			return Metrics{}, runtimeFailure(ctx.Err())
		}
		var exited *exec.ExitError
		if errors.As(err, &exited) && exited.ExitCode() == 2 {
			return Metrics{}, gerror.New("volume3D rejected invalid source geometry")
		}
		if errors.As(err, &exited) && exited.ExitCode() == -1 {
			return Metrics{}, sourceFailure(err)
		}
		return Metrics{}, runtimeFailure(err)
	}
	metrics, err := ValidateMetrics(output.Bytes())
	if err != nil {
		return Metrics{}, sourceFailure(err)
	}
	var provenance struct {
		Backend  string `json:"backend"`
		Revision string `json:"sdkRevision"`
		SHA256   string `json:"sha256"`
	}
	if err = json.Unmarshal(output.Bytes(), &provenance); err != nil {
		return Metrics{}, sourceFailure(err)
	}
	digest := sha256.Sum256(data)
	backend := "manifold"
	if format == STEP || format == STP {
		backend = "opencascade"
	}
	if provenance.Revision != "1d2c2dca9428f5e5bd666c632c6aeca4b36e1308" || provenance.Backend != backend || provenance.SHA256 != hex.EncodeToString(digest[:]) || metrics.Triangles > config.MaxTriangles || metrics.UnitAssumed != (format == STL || format == OBJ) {
		return Metrics{}, runtimeFailure(gerror.New("geometry worker provenance does not match the source or configured SDK"))
	}
	return metrics, nil
}

// boundedOutput prevents native diagnostics or malformed worker JSON from exhausting host memory.
type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(value []byte) (int, error) {
	if len(value) > 64*1024-b.Len() {
		return 0, sourceFailure(gerror.New("geometry worker output exceeds budget"))
	}
	return b.Buffer.Write(value)
}
