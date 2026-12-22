// Exercise upload replay and competing archives without retaining request-owned streams in a background worker.

package modeling

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// TestUploadStreamBudget verifies multipart and one-way streams use actual size and identical bytes.
func TestUploadStreamBudget(t *testing.T) {
	const data = "original"
	file := strings.NewReader("skip" + data)
	if _, err := file.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	want := bufferedSource([]byte(data))
	for _, reader := range []io.Reader{file, bytes.NewBufferString(data)} {
		source, err := prepareUpload(reader, int64(len(data)))
		if err != nil || source.hash != want.hash || source.size != want.size {
			t.Fatalf("invalid source metadata: %+v %v", source, err)
		}
		if reader == file && source.body != file {
			t.Fatal("seekable multipart file was copied")
		}
		raw, err := io.ReadAll(source.body)
		if err != nil || string(raw) != data {
			t.Fatalf("rewound to the wrong offset: %q %v", raw, err)
		}
	}
	for _, reader := range []io.Reader{strings.NewReader(""), bytes.NewBuffer(nil), strings.NewReader(data), bytes.NewBufferString(data)} {
		if _, err := prepareUpload(reader, 4); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("accepted empty or oversized stream: %v", err)
		}
	}
}

// competingArchive simulates storage losing the write race after consuming a prefix.
type competingArchive struct {
	*testStorage
	winner string
}

func (s *competingArchive) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	if _, err := io.CopyN(io.Discard, in.Body, 1); err != nil {
		return nil, err
	}
	if s.winner == "" {
		return &storagecap.PutOutput{}, nil
	}
	s.data[in.Path] = []byte(s.winner)
	return nil, domain.Conflict()
}

// TestArchiveWriteRace never accepts a partial write or different bytes at the expected path.
func TestArchiveWriteRace(t *testing.T) {
	for _, winner := range []string{"source", "target", ""} {
		store := &competingArchive{testStorage: &testStorage{data: make(map[string][]byte)}, winner: winner}
		svc := &serviceImpl{storage: store, config: Config{MaxBytes: MaxUploadBytes}}
		for range 2 {
			source, err := prepareUpload(strings.NewReader("source"), MaxUploadBytes)
			if err != nil {
				t.Fatal(err)
			}
			err = svc.ensureModelArchive(t.Context(), "model", source)
			switch winner {
			case "source":
				if err != nil {
					t.Fatal("matching archive rejected", err)
				}
			case "target":
				if !bizerr.Is(err, domain.CodeConflict) {
					t.Fatal("wrong archive accepted", err)
				}
			case "":
				if !bizerr.Is(err, domain.CodeUnavailable) {
					t.Fatal("short write reported success", err)
				}
			}
		}
	}
}
