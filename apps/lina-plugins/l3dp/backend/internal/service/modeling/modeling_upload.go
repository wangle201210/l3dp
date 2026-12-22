// Upload registers a single private archive directly, with no parallel file-center object.
package modeling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// privateFilePrefix separates scoped references from historical host file IDs.
const privateFilePrefix = "model-"

// modelSource is read synchronously during registration. Its size and digest come from
// the actual bytes, not multipart metadata. The caller retains ownership of its reader.
type modelSource struct {
	body io.Reader
	size int64
	hash string
}

// bufferedSource keeps one replayable copy for one-way streams and imported file-center content.
func bufferedSource(data []byte) modelSource {
	digest := sha256.Sum256(data)
	return modelSource{body: bytes.NewReader(data), size: int64(len(data)), hash: hex.EncodeToString(digest[:])}
}

// hashSource inspects at most one byte beyond the budget, with constant-size scratch space.
func hashSource(reader io.Reader, limit int64) (string, int64, error) {
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(reader, limit+1))
	if err != nil {
		return "", 0, domain.Unavailable(err)
	}
	if n == 0 || n > limit {
		return "", 0, domain.Invalid()
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// prepareUpload reuses the multipart file, including a disk-backed section of a larger request.
func prepareUpload(reader io.Reader, limit int64) (modelSource, error) {
	file, ok := reader.(io.ReadSeeker)
	if !ok {
		data, err := readSource(io.NopCloser(reader), limit)
		if err != nil {
			return modelSource{}, err
		}
		return bufferedSource(data), nil
	}
	start, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return modelSource{}, domain.Unavailable(err)
	}
	hash, size, err := hashSource(file, limit)
	if err != nil {
		return modelSource{}, err
	}
	if offset, err := file.Seek(start, io.SeekStart); err != nil || offset != start {
		return modelSource{}, domain.Unavailable(err)
	}
	return modelSource{body: file, size: size, hash: hash}, nil
}

// Upload bounds the actual stream independently of the declared size and commits before dispatch.
func (s *serviceImpl) Upload(ctx context.Context, filename string, reader io.Reader, size int64) (UploadedFile, error) {
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return UploadedFile{}, err
	}
	filename = filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	if reader == nil || len(filename) > 255 || strings.ContainsRune(filename, 0) || size < 0 || size > s.config.MaxBytes || !geometry.ValidFormat(ext) {
		return UploadedFile{}, domain.Invalid()
	}
	source, err := prepareUpload(reader, s.config.MaxBytes)
	if err != nil {
		return UploadedFile{}, err
	}
	id, err := domain.Number(privateFilePrefix)
	if err != nil {
		return UploadedFile{}, err
	}
	model, err := s.registerSource(ctx, cid, id, filename, ext, source)
	if err != nil {
		return UploadedFile{}, err
	}
	return UploadedFile{FileID: model.FileID, Filename: filename, SizeBytes: model.SizeBytes}, nil
}
