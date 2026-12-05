// This file streams registered customers' supported model sources into the official file center with a fixed byte ceiling.
// The owner still manages metadata, temporary spooling and storage; the plugin counts actual bytes without buffering a 100 MiB upload.

package modeling

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"lina-core/pkg/plugin/capability/filecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// Upload authorizes before owner I/O and treats a declared size only as an early rejection hint, never an authoritative source snapshot.
func (s *serviceImpl) Upload(ctx context.Context, filename string, reader io.Reader, size int64) (UploadedFile, error) {
	if _, err := s.access.RegisteredCustomer(ctx); err != nil {
		return UploadedFile{}, err
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	if reader == nil || filename == "" || len(filename) > 255 || size < 0 || size > s.config.MaxBytes || !geometry.ValidFormat(extension) {
		return UploadedFile{}, domain.Invalid()
	}
	limited := &uploadReader{source: reader, remaining: s.config.MaxBytes}
	file, err := s.files.Upload(ctx, filecap.UploadInput{Filename: filename, BusinessScene: "other", Reader: limited, SizeBytes: size})
	if limited.exceeded {
		return UploadedFile{}, domain.Invalid()
	}
	if err != nil {
		return UploadedFile{}, err
	}
	if limited.consumed == 0 {
		return UploadedFile{}, domain.Invalid()
	}
	if file == nil || file.ID == "" {
		return UploadedFile{}, domain.Unavailable(nil)
	}
	return UploadedFile{FileID: string(file.ID), Filename: file.Name, SizeBytes: limited.consumed}, nil
}

// uploadReader makes the owner see a read failure before it can store an oversized file; exact-limit input still reaches EOF normally.
type uploadReader struct {
	source    io.Reader
	remaining int64
	consumed  int64
	exceeded  bool
}

func (r *uploadReader) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return 0, nil
	}
	if r.remaining == 0 {
		var probe [1]byte
		n, err := r.source.Read(probe[:])
		if n > 0 {
			r.exceeded = true
			return 0, domain.Invalid()
		}
		return 0, err
	}
	if int64(len(buffer)) > r.remaining {
		buffer = buffer[:int(r.remaining)]
	}
	n, err := r.source.Read(buffer)
	r.remaining -= int64(n)
	r.consumed += int64(n)
	if errors.Is(err, io.EOF) && r.consumed == 0 {
		return 0, domain.Invalid()
	}
	return n, err
}
