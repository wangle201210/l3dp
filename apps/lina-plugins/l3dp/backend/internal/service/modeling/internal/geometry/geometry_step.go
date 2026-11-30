// This file invokes the configured OCCT executable with model bytes on stdin and bounded JSON output.

package geometry

import (
	"bytes"
	"context"
	"errors"
	"github.com/gogf/gf/v2/errors/gerror"
	"os/exec"
)

// errRuntimeUnavailable marks trusted worker/configuration failures separately from invalid uploaded geometry.
var errRuntimeUnavailable = gerror.New("geometry runtime is temporarily unavailable")

// IsRuntimeUnavailable reports whether retrying the same original model can recover after infrastructure is restored.
func IsRuntimeUnavailable(err error) bool { return errors.Is(err, errRuntimeUnavailable) }

// runtimeFailure retains a diagnosable internal cause while exposing one stable retry classification to the owning service.
func runtimeFailure(err error) error {
	return gerror.Wrap(errors.Join(errRuntimeUnavailable, err), "geometry worker operation could not complete")
}

// parseSTEP never executes uploaded content: command and arguments are deployment-owned values.
func parseSTEP(ctx context.Context, data []byte, command []string) (Metrics, error) {
	if len(command) == 0 {
		return Metrics{}, runtimeFailure(gerror.New("OCCT STEP worker is not configured"))
	}
	var output, diagnostic boundedOutput
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = &output
	cmd.Stderr = &diagnostic
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Metrics{}, runtimeFailure(ctx.Err())
		}
		var exited *exec.ExitError
		if errors.As(err, &exited) && exited.ExitCode() == 2 {
			return Metrics{}, gerror.New("OCCT rejected invalid STEP source geometry")
		}
		return Metrics{}, runtimeFailure(err)
	}
	if output.Len() > 64*1024 {
		return Metrics{}, runtimeFailure(gerror.New("OCCT worker output exceeds budget"))
	}
	metrics, err := ValidateMetrics(output.Bytes())
	if err != nil {
		return Metrics{}, runtimeFailure(err)
	}
	return metrics, nil
}

// boundedOutput prevents malformed worker diagnostics from growing the host process without limit.
type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > 64*1024-b.Len() {
		return 0, gerror.New("geometry worker output exceeds budget")
	}
	return b.Buffer.Write(p)
}
