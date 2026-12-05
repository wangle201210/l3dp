//go:build ignore

// This file streams one trusted CAD source through public Gmsh APIs and emits a bounded binary STL only after validating it completely.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	volume3d "github.com/wangle201210/volume3D"
)

// Preview budgets are smaller than the 100 MiB single-file measurement ceiling and cannot be raised by arguments.
const (
	maxPreviewSourceBytes int64 = 32 * 1024 * 1024
	maxPreviewTriangles         = 200_000
	maxPreviewOutputBytes       = 84 + 50*maxPreviewTriangles
	previewHeader               = "L3DP_PREVIEW_V1 "
)

// executePreview uses private fixed filenames, never an uploaded path, script, executable or output destination.
func executePreview(input io.Reader, output, diagnostic io.Writer, format volume3d.Format, maxTriangles int) (exit int) {
	if format != volume3d.FormatSTEP && format != volume3d.FormatSTP {
		return failure(diagnostic, "CAD preview accepts only STEP or STP", 2)
	}
	if maxTriangles <= 0 {
		return failure(diagnostic, "invalid trusted preview triangle budget", 3)
	}
	maxTriangles = min(maxTriangles, maxPreviewTriangles)
	directory, err := os.MkdirTemp("", "l3dp-cad-preview-")
	if err != nil {
		return failure(diagnostic, "create private CAD preview workspace failed", 3)
	}
	defer func() {
		if err := os.RemoveAll(directory); err != nil {
			exit = failure(diagnostic, "remove private CAD preview workspace failed", 3)
		}
	}()
	source, err := os.OpenFile(filepath.Join(directory, "source.step"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return failure(diagnostic, "write private CAD preview source failed", 3)
	}
	digest := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(source, digest), io.LimitReader(input, maxPreviewSourceBytes+1))
	closeErr := source.Close()
	if copyErr != nil || closeErr != nil {
		return failure(diagnostic, "snapshot CAD preview source failed", 3)
	}
	if size == 0 {
		return failure(diagnostic, "CAD preview source is empty", 2)
	}
	if size > maxPreviewSourceBytes {
		return failure(diagnostic, "CAD preview source exceeds preview budget", 4)
	}
	meshPath := filepath.Join(directory, "preview.stl")
	if exit := renderCADPreview(source.Name(), meshPath, maxTriangles); exit != 0 {
		return failure(diagnostic, "CAD preview conversion could not complete within its geometry budgets", exit)
	}
	stat, err := os.Stat(meshPath)
	if err != nil {
		return failure(diagnostic, "read CAD preview output metadata failed", 3)
	}
	if stat.Size() > maxPreviewOutputBytes {
		return failure(diagnostic, "CAD preview output exceeds preview budget", 4)
	}
	data, err := os.ReadFile(meshPath)
	if err != nil {
		return failure(diagnostic, "read private CAD preview output failed", 3)
	}
	if err := validatePreviewSTL(data, maxTriangles); err != nil {
		return failure(diagnostic, "CAD preview output is not a valid bounded binary STL", 2)
	}
	// The header proves which original source produced this display mesh. It is not a metric or pricing result.
	copy(data[:16], previewHeader)
	hex.Encode(data[16:80], digest.Sum(nil))
	if _, err := output.Write(data); err != nil {
		return failure(diagnostic, "write CAD preview output failed", 3)
	}
	return 0
}

// validatePreviewSTL rejects truncation, oversized output and nonfinite native output before writing a single byte to stdout.
func validatePreviewSTL(data []byte, maxTriangles int) error {
	if len(data) < 84 || len(data) > maxPreviewOutputBytes || len(previewHeader) != 16 {
		return fmt.Errorf("invalid binary STL size")
	}
	triangles := int(binary.LittleEndian.Uint32(data[80:84]))
	if triangles < 1 || triangles > maxTriangles || triangles > maxPreviewTriangles || len(data) != 84+50*triangles {
		return fmt.Errorf("invalid binary STL triangle count")
	}
	for index := 0; index < triangles; index++ {
		for coordinate := 0; coordinate < 12; coordinate++ {
			start := 84 + 50*index + 4*coordinate
			value := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[start : start+4])))
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return fmt.Errorf("nonfinite binary STL coordinate")
			}
		}
	}
	return nil
}
