// This file resolves 3MF build items, object components, declared units and affine transforms.

package geometry

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"github.com/gogf/gf/v2/errors/gerror"
	"io"
	"math"
	"strconv"
	"strings"
)

type model3MF struct {
	Unit    string      `xml:"unit,attr"`
	Objects []object3MF `xml:"resources>object"`
	Items   []item3MF   `xml:"build>item"`
}
type vertex3MF struct {
	X float64 `xml:"x,attr"`
	Y float64 `xml:"y,attr"`
	Z float64 `xml:"z,attr"`
}
type triangle3MF struct {
	A int `xml:"v1,attr"`
	B int `xml:"v2,attr"`
	C int `xml:"v3,attr"`
}
type object3MF struct {
	ID         int           `xml:"id,attr"`
	Vertices   []vertex3MF   `xml:"mesh>vertices>vertex"`
	Triangles  []triangle3MF `xml:"mesh>triangles>triangle"`
	Components []item3MF     `xml:"components>component"`
}
type item3MF struct {
	ObjectID  int    `xml:"objectid,attr"`
	Transform string `xml:"transform,attr"`
	Path      string `xml:"path,attr"`
}
type matrix [12]float64

// identity3MF returns the row-vector layout specified by the 3MF Core format.
func identity3MF() matrix { return matrix{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0} }
func transform3MF(raw string) (matrix, error) {
	if raw == "" {
		return identity3MF(), nil
	}
	fields := strings.Fields(raw)
	if len(fields) != 12 {
		return matrix{}, gerror.New("invalid 3MF transform")
	}
	var m matrix
	for i, s := range fields {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return m, gerror.New("non-finite 3MF transform")
		}
		m[i] = v
	}
	return m, nil
}
func apply3MF(m matrix, p point) point {
	return point{p[0]*m[0] + p[1]*m[3] + p[2]*m[6] + m[9], p[0]*m[1] + p[1]*m[4] + p[2]*m[7] + m[10], p[0]*m[2] + p[1]*m[5] + p[2]*m[8] + m[11]}
}
func compose3MF(parent, child matrix) matrix {
	var m matrix
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				m[r*3+c] += child[r*3+k] * parent[k*3+c]
			}
		}
	}
	t := apply3MF(parent, point{child[9], child[10], child[11]})
	copy(m[9:], t[:])
	return m
}

// read3MF obtains the bounded core model part without extracting uploaded archive paths.
func read3MF(data []byte) (model3MF, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return model3MF{}, gerror.Wrap(err, "invalid 3MF package")
	}
	for _, file := range zr.File {
		if !strings.EqualFold(strings.TrimPrefix(file.Name, "/"), "3D/3dmodel.model") {
			continue
		}
		if file.UncompressedSize64 > 100*1024*1024 {
			return model3MF{}, gerror.New("3MF model part exceeds parsing budget")
		}
		reader, err := file.Open()
		if err != nil {
			return model3MF{}, gerror.Wrap(err, "open 3MF model")
		}
		body, readErr := io.ReadAll(io.LimitReader(reader, 100*1024*1024+1))
		closeErr := reader.Close()
		if readErr != nil {
			return model3MF{}, gerror.Wrap(readErr, "read 3MF model")
		}
		if closeErr != nil {
			return model3MF{}, gerror.Wrap(closeErr, "close 3MF model")
		}
		if len(body) > 100*1024*1024 {
			return model3MF{}, gerror.New("3MF model part exceeds parsing budget")
		}
		var model model3MF
		if err = xml.Unmarshal(body, &model); err != nil {
			return model, gerror.Wrap(err, "parse 3MF model XML")
		}
		if len(model.Items) == 0 {
			return model, gerror.New("3MF build geometry is missing")
		}
		return model, nil
	}
	return model3MF{}, gerror.New("3MF core model part is missing")
}

// unit3MF maps the standardized source unit into millimeters before geometry measurement.
func unit3MF(unit string) (float64, error) {
	switch unit {
	case "", "millimeter":
		return 1, nil
	case "micron":
		return .001, nil
	case "centimeter":
		return 10, nil
	case "meter":
		return 1000, nil
	case "inch":
		return 25.4, nil
	case "foot":
		return 304.8, nil
	default:
		return 0, gerror.New("unsupported 3MF unit")
	}
}

// build3MF accumulates individually closed mesh instances, permitting mirrored and adjacent distinct objects.
type build3MF struct {
	objects      map[int]object3MF
	factor       float64
	maxTriangles int
	count        int
	volume       float64
	lo, hi       point
}

// addMesh validates each solid separately so opposite instance transforms cannot cancel its material volume.
func (b *build3MF) addMesh(o object3MF, m matrix) error {
	if b.count+len(o.Triangles) > b.maxTriangles {
		return gerror.New("3MF triangle limit exceeded")
	}
	tris := make([]triangle, 0, len(o.Triangles))
	for _, tri := range o.Triangles {
		var t triangle
		for i, index := range [3]int{tri.A, tri.B, tri.C} {
			if index < 0 || index >= len(o.Vertices) {
				return gerror.New("3MF triangle index out of bounds")
			}
			v := o.Vertices[index]
			t[i] = apply3MF(m, point{v.X, v.Y, v.Z})
			for axis := range 3 {
				t[i][axis] *= b.factor
			}
		}
		tris = append(tris, t)
	}
	metrics, err := measure(tris, false)
	if err != nil {
		return err
	}
	volume, err := strconv.ParseFloat(metrics.VolumeCM3, 64)
	if err != nil {
		return gerror.Wrap(err, "read 3MF solid volume")
	}
	b.volume += volume
	b.count += len(tris)
	for _, tri := range tris {
		for _, p := range tri {
			for axis, x := range p {
				b.lo[axis] = min(b.lo[axis], x)
				b.hi[axis] = max(b.hi[axis], x)
			}
		}
	}
	return nil
}

// render resolves component instances with bounded recursion and no external file access.
func (b *build3MF) render(id int, m matrix, depth int) error {
	if depth > 32 {
		return gerror.New("cyclic or excessive 3MF component nesting")
	}
	o, ok := b.objects[id]
	if !ok {
		return gerror.New("3MF build references missing object")
	}
	if len(o.Triangles) > 0 && len(o.Components) > 0 {
		return gerror.New("3MF object mixes mesh and components")
	}
	if len(o.Triangles) > 0 {
		if err := b.addMesh(o, m); err != nil {
			return err
		}
	}
	for _, child := range o.Components {
		if child.Path != "" {
			return gerror.New("3MF external component parts are unsupported")
		}
		local, err := transform3MF(child.Transform)
		if err != nil {
			return err
		}
		if err = b.render(child.ObjectID, compose3MF(m, local), depth+1); err != nil {
			return err
		}
	}
	return nil
}

// parse3MF measures the package's actual transformed build, rejecting unsupported external references.
func parse3MF(data []byte, maxTriangles int) (Metrics, error) {
	model, err := read3MF(data)
	if err != nil {
		return Metrics{}, err
	}
	factor, err := unit3MF(model.Unit)
	if err != nil {
		return Metrics{}, err
	}
	b := build3MF{objects: make(map[int]object3MF, len(model.Objects)), factor: factor, maxTriangles: maxTriangles, lo: point{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: point{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	for _, object := range model.Objects {
		if object.ID <= 0 {
			return Metrics{}, gerror.New("invalid 3MF object ID")
		}
		if _, ok := b.objects[object.ID]; ok {
			return Metrics{}, gerror.New("duplicate 3MF object ID")
		}
		b.objects[object.ID] = object
	}
	for _, item := range model.Items {
		if item.Path != "" {
			return Metrics{}, gerror.New("3MF external build parts are unsupported")
		}
		m, err := transform3MF(item.Transform)
		if err != nil {
			return Metrics{}, err
		}
		if err = b.render(item.ObjectID, m, 0); err != nil {
			return Metrics{}, err
		}
	}
	if b.volume <= 0 || math.IsInf(b.volume, 0) || b.count == 0 {
		return Metrics{}, gerror.New("3MF build contains no finite solid")
	}
	result := Metrics{VolumeCM3: decimal(b.volume), Unit: "mm", Watertight: true, Triangles: b.count}
	for axis := range 3 {
		result.DimensionsMM[axis] = decimal(b.hi[axis] - b.lo[axis])
	}
	return result, nil
}
