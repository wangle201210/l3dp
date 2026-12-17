// Upload registers a single private archive directly, with no parallel file-center object.
package modeling

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// privateFilePrefix separates scoped references from historical host file IDs.
const privateFilePrefix = "model-"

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
	data, err := readSource(io.NopCloser(reader), s.config.MaxBytes)
	if err != nil {
		return UploadedFile{}, err
	}
	id, err := domain.Number(privateFilePrefix)
	if err != nil {
		return UploadedFile{}, err
	}
	model, err := s.registerSource(ctx, cid, id, filename, ext, data)
	if err != nil {
		return UploadedFile{}, err
	}
	return UploadedFile{FileID: model.FileID, Filename: filename, SizeBytes: model.SizeBytes}, nil
}
