// This file reads actual STL and OBJ triangles without trusting declared volumes or normals.

package geometry

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"github.com/gogf/gf/v2/errors/gerror"
	"math"
	"strconv"
	"strings"
)

// parseSTL handles binary records and ASCII facets, with exact declared-record bounds.
func parseSTL(data []byte, maxTriangles int) ([]triangle, error) {
	if len(data) >= 84 {
		count := uint64(binary.LittleEndian.Uint32(data[80:84]))
		if 84+count*50 == uint64(len(data)) {
			if count == 0 || count > uint64(maxTriangles) {
				return nil, gerror.New("STL triangle limit exceeded")
			}
			out := make([]triangle, int(count))
			for i := range out {
				offset := 84 + i*50 + 12
				for v := range 3 {
					for axis := range 3 {
						out[i][v][axis] = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[offset : offset+4])))
						offset += 4
					}
				}
			}
			return out, nil
		}
	}
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("solid")) {
		return nil, gerror.New("STL content header is invalid")
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var out []triangle
	var current triangle
	vertices := 0
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 || fields[0] != "vertex" {
			continue
		}
		if len(fields) != 4 {
			return nil, gerror.New("invalid ASCII STL vertex")
		}
		for axis := range 3 {
			v, err := strconv.ParseFloat(fields[axis+1], 64)
			if err != nil {
				return nil, gerror.Wrap(err, "invalid STL coordinate")
			}
			current[vertices][axis] = v
		}
		vertices++
		if vertices == 3 {
			out = append(out, current)
			vertices = 0
			if len(out) > maxTriangles {
				return nil, gerror.New("STL triangle limit exceeded")
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, gerror.Wrap(err, "read ASCII STL")
	}
	if vertices != 0 || len(out) == 0 {
		return nil, gerror.New("incomplete ASCII STL geometry")
	}
	return out, nil
}

// parseOBJ triangulates polygon faces and resolves positive or relative indices; texture/normal data do not affect geometry.
func parseOBJ(data []byte, maxTriangles int) ([]triangle, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var points []point
	var out []triangle
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "v":
			if len(fields) != 4 && len(fields) != 5 {
				return nil, gerror.New("invalid OBJ vertex")
			}
			var p point
			for i := range 3 {
				v, err := strconv.ParseFloat(fields[i+1], 64)
				if err != nil {
					return nil, gerror.Wrap(err, "invalid OBJ coordinate")
				}
				p[i] = v
			}
			if len(fields) == 5 {
				w, err := strconv.ParseFloat(fields[4], 64)
				if err != nil || w == 0 {
					return nil, gerror.New("invalid OBJ homogeneous coordinate")
				}
				for i := range 3 {
					p[i] /= w
				}
			}
			points = append(points, p)
			if len(points) > maxTriangles*3 {
				return nil, gerror.New("OBJ vertex limit exceeded")
			}
		case "f":
			if len(fields) < 4 {
				return nil, gerror.New("invalid OBJ face")
			}
			face := make([]point, len(fields)-1)
			for i, raw := range fields[1:] {
				indexText, _, _ := strings.Cut(raw, "/")
				idx, err := strconv.Atoi(indexText)
				if err != nil || idx == 0 {
					return nil, gerror.New("invalid OBJ face index")
				}
				if idx < 0 {
					idx = len(points) + idx
				} else {
					idx--
				}
				if idx < 0 || idx >= len(points) {
					return nil, gerror.New("OBJ face index is out of bounds")
				}
				face[i] = points[idx]
			}
			for i := 1; i < len(face)-1; i++ {
				out = append(out, triangle{face[0], face[i], face[i+1]})
				if len(out) > maxTriangles {
					return nil, gerror.New("OBJ triangle limit exceeded")
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, gerror.Wrap(err, "read OBJ")
	}
	return out, nil
}
