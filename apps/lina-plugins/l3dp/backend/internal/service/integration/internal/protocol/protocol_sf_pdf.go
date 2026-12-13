// This file validates signed waybill PDFs before publication. It never renders a PDF, opens external files or follows actions.

package protocol

import (
	"bytes"
	"io"
	"strconv"

	"github.com/benoitkugler/pdf/model"
	"github.com/benoitkugler/pdf/reader/file"
	"github.com/benoitkugler/pdf/reader/parser"
	"github.com/benoitkugler/pdf/reader/streams"
)

// ValidWaybillPDF requires a readable catalog, a finite page tree and decodable, non-empty page instructions.
// Only authenticated callback bytes or copies in the plugin's private store reach this parser.
func ValidWaybillPDF(data []byte) (valid bool) {
	if len(data) < 100 || len(data) > MaxWaybillBytes || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return false
	}
	// The PDF reader can recover some damaged cross references. Reject a missing or misplaced final offset.
	end := bytes.TrimRight(data, " \t\n\r")
	marker := bytes.LastIndex(end, []byte("startxref"))
	if marker < 0 || len(end)-marker < len("startxref0%%EOF") || !bytes.HasSuffix(end, []byte("%%EOF")) {
		return false
	}
	offset, err := strconv.Atoi(string(bytes.TrimSpace(end[marker+9 : len(end)-5])))
	if err != nil || offset < 9 || offset >= marker {
		return false
	}
	if !bytes.HasPrefix(data[offset:], []byte("xref")) && (data[offset] < '0' || data[offset] > '9') {
		return false
	}
	// Treat malformed object graphs rejected by the third-party decoder as invalid input.
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	doc, err := file.Read(bytes.NewReader(data), nil)
	if err != nil || doc.Encrypt != nil || !validPDFVersion(doc.HeaderVersion) {
		return false
	}
	root, ok := doc.ResolveObject(doc.Root).(model.ObjDict)
	if !ok || root["Type"] != model.ObjName("Catalog") {
		return false
	}
	tree := pageCheck{objects: doc.XrefTable, seen: make(map[int]bool), remaining: 4 * MaxWaybillBytes}
	return tree.pages(root["Pages"], 0) > 0
}

// validPDFVersion rejects malformed headers that tolerant readers otherwise ignore.
func validPDFVersion(version string) bool {
	return version == "2.0" || (len(version) == 3 && version[:2] == "1." && version[2] >= '0' && version[2] <= '7')
}

// pageCheck shares the decompression budget and visited references across the entire signed file.
type pageCheck struct {
	objects   file.XrefTable
	seen      map[int]bool
	remaining int64
}

// pages returns zero on missing, cyclic, empty or inconsistent branches, including a fake /Count.
func (p *pageCheck) pages(node model.Object, depth int) int {
	ref, ok := node.(model.ObjIndirectRef)
	if !ok || depth > 64 || p.seen[ref.ObjectNumber] {
		return 0
	}
	p.seen[ref.ObjectNumber] = true
	dict, ok := p.objects.ResolveObject(ref).(model.ObjDict)
	if !ok {
		return 0
	}
	switch dict["Type"] {
	case model.ObjName("Page"):
		if depth == 0 || !p.content(dict["Contents"]) {
			return 0
		}
		return 1
	case model.ObjName("Pages"):
		kids, _ := p.objects.ResolveObject(dict["Kids"]).(model.ObjArray)
		count, _ := p.objects.ResolveObject(dict["Count"]).(model.ObjInt)
		total := 0
		for _, kid := range kids {
			n := p.pages(kid, depth+1)
			if n == 0 {
				return 0
			}
			total += n
		}
		if total == int(count) {
			return total
		}
	}
	return 0
}

// content handles both single streams and ordered stream arrays without decompressing embedded page images.
func (p *pageCheck) content(value model.Object) bool {
	value = p.objects.ResolveObject(value)
	parts, ok := value.(model.ObjArray)
	if !ok {
		parts = model.ObjArray{value}
	}
	var page bytes.Buffer
	for _, part := range parts {
		stream, ok := p.objects.ResolveObject(part).(model.ObjStream)
		if !ok {
			return false
		}
		filters, err := parser.ParseFilters(stream.Args["Filter"], stream.Args["DecodeParms"], func(obj model.Object) (model.Object, error) {
			return p.objects.ResolveObject(obj), nil
		})
		if err != nil {
			return false
		}
		reader, err := streams.DecodeFilters(filters, bytes.NewReader(stream.Content))
		if err != nil {
			return false
		}
		n, err := io.Copy(&page, io.LimitReader(reader, p.remaining+1))
		if err != nil || n > p.remaining {
			return false
		}
		p.remaining -= n
	}
	if len(bytes.TrimSpace(page.Bytes())) == 0 {
		return false
	}
	_, err := parser.ParseContentResources(page.Bytes(), nil)
	return err == nil
}
