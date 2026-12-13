// Package waybillpdf builds a small single-page PDF for independent protocol and storage tests.
// The optional binary comment keeps object offsets intact while testing exact callback byte limits.
package waybillpdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
)

// Fixture returns new bytes on each call. A zero size uses the natural size of the document.
func Fixture(size int) []byte {
	return makePDF(size, "<< /Length 16 >>\nstream\n0 0 10 10 re f\n\nendstream")
}

// Compressed builds a FlateDecode page stream with an accurate encoded length.
func Compressed() ([]byte, error) {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write([]byte("0 0 10 10 re f\n")); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return makePDF(0, fmt.Sprintf("<< /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", buf.Len(), buf.Bytes())), nil
}

// makePDF computes the actual cross-reference offsets for the given stream.
func makePDF(size int, stream string) []byte {
	data := []byte("%PDF-1.7\n")
	var offsets []int
	for i, body := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 215 368] /Resources <<>> /Contents 4 0 R >>",
		stream,
	} {
		offsets = append(offsets, len(data))
		data = fmt.Appendf(data, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := len(data)
	data = append(data, "xref\n0 5\n0000000000 65535 f \n"...)
	for _, offset := range offsets {
		data = fmt.Appendf(data, "%010d 00000 n \n", offset)
	}
	data = fmt.Appendf(data, "trailer\n<< /Size 5 /Root 1 0 R >>\n")
	end := fmt.Sprintf("startxref\n%d\n%%%%EOF", xref)
	if n := size - len(data) - len(end); n >= 2 {
		data = append(data, '%')
		data = append(data, bytes.Repeat([]byte{0xff}, n-2)...)
		data = append(data, '\n')
	}
	return append(data, end...)
}
