// This file validates the trusted CAD preview process output and keeps its mesh budget independent from measured pricing geometry.

package geometry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"os/exec"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/logger"
)

// CAD preview limits match the trusted worker protocol, including the source digest in its STL header.
const (
	previewHeaderPrefix = "L3DP_PREVIEW_V1 "
	previewMaxTriangles = 200_000
	previewMaxBytes     = 84 + previewMaxTriangles*50
)

// errPreviewLimit separates resource refusal from unconfigured or broken runtime dependencies.
var errPreviewLimit = gerror.New("CAD preview exceeds its resource budget")

// IsPreviewLimit allows the caller to return a stable, actionable preview refusal without exposing worker diagnostics.
func IsPreviewLimit(err error) bool { return errors.Is(err, errPreviewLimit) }

// previewOutput refuses bytes beyond the promised bounded binary mesh, independently from subprocess exit status.
type previewOutput struct {
	bytes.Buffer
	exceeded bool
}

func (out *previewOutput) Write(data []byte) (int, error) {
	if len(data) > previewMaxBytes-out.Len() {
		out.exceeded = true
		return 0, errPreviewLimit
	}
	return out.Buffer.Write(data)
}

// previewWorker runs deployment-owned arguments only and checks both binary shape and original-source provenance.
func previewWorker(ctx context.Context, format Format, data []byte, config Config) ([]byte, error) {
	if len(config.WorkerCommand) == 0 {
		return nil, runtimeFailure(gerror.New("CAD preview worker is not configured"))
	}
	arguments := append([]string(nil), config.WorkerCommand[1:]...)
	arguments = append(arguments, "--preview", "--format="+string(format), "--max-triangles=200000")
	// A killed worker cannot run its cleanup; the host owns the temporary root and removes it after every exit.
	workingDir, err := os.MkdirTemp("", "l3dp-preview-")
	if err != nil {
		return nil, runtimeFailure(err)
	}
	defer func() {
		if err := os.RemoveAll(workingDir); err != nil {
			logger.Warningf(ctx, "l3dp CAD preview temporary cleanup failed: %v", err)
		}
	}()
	var (
		output     previewOutput
		diagnostic boundedOutput
		command    = exec.CommandContext(ctx, config.WorkerCommand[0], arguments...)
	)
	command.Stdin = bytes.NewReader(data)
	command.Env = append(os.Environ(), "TMPDIR="+workingDir, "TMP="+workingDir, "TEMP="+workingDir)
	command.Stdout, command.Stderr = &output, &diagnostic
	err = command.Run()
	if output.exceeded {
		return nil, errPreviewLimit
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, runtimeFailure(ctx.Err())
		}
		var exited *exec.ExitError
		if errors.As(err, &exited) && exited.ExitCode() == 4 {
			return nil, errPreviewLimit
		}
		return nil, runtimeFailure(err)
	}
	digest := sha256.Sum256(data)
	if err := validatePreviewSTL(output.Bytes(), hex.EncodeToString(digest[:])); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// PreviewHeaderBytes is the fixed binary STL prefix that carries source provenance and the triangle count.
const PreviewHeaderBytes = 84

// PreviewSize checks a cached preview header against the original source digest and returns the exact object size it promises.
// Coordinates were validated before the object was stored; streaming callers therefore need only provenance and framing.
func PreviewSize(header []byte, digest string) (int64, error) {
	if len(header) != PreviewHeaderBytes || string(header[:80]) != previewHeaderPrefix+digest {
		return 0, runtimeFailure(gerror.New("cached CAD preview provenance or header is invalid"))
	}
	triangles := binary.LittleEndian.Uint32(header[80:84])
	if triangles == 0 || triangles > previewMaxTriangles {
		return 0, runtimeFailure(gerror.New("cached CAD preview triangle count is invalid"))
	}
	return PreviewHeaderBytes + int64(triangles)*50, nil
}

// validatePreviewSTL rejects wrong-source, empty, truncated, oversized and nonfinite meshes before any bytes reach the browser.
func validatePreviewSTL(data []byte, digest string) error {
	if len(data) > previewMaxBytes {
		return errPreviewLimit
	}
	if len(data) < 84 || string(data[:80]) != previewHeaderPrefix+digest {
		return runtimeFailure(gerror.New("CAD preview provenance or header is invalid"))
	}
	triangles := binary.LittleEndian.Uint32(data[80:84])
	if triangles > previewMaxTriangles {
		return errPreviewLimit
	}
	if triangles == 0 || int64(len(data)) != 84+int64(triangles)*50 {
		return runtimeFailure(gerror.New("CAD preview mesh length is invalid"))
	}
	for offset := 84; offset < len(data); offset += 50 {
		for coordinate := range 12 {
			start := offset + coordinate*4
			value := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[start : start+4])))
			if math.IsInf(value, 0) || math.IsNaN(value) {
				return runtimeFailure(gerror.New("CAD preview contains nonfinite coordinates"))
			}
		}
	}
	return nil
}
