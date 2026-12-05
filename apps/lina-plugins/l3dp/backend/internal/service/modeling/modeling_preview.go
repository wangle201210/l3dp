// This file authorizes bounded read-only model previews from immutable archives; it never changes geometry, retry state, files or commercial snapshots.

package modeling

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// Interactive preview budgets protect browsers and the host independently from the 100 MiB upload and 500 MiB order ceilings.
const (
	maxPreviewSourceBytes = 32 * 1024 * 1024
	maxPreviewTriangles   = 500_000
	maxPreviewZipBytes    = 64 * 1024 * 1024
	maxPreviewZipEntries  = 128
	previewTimeout        = 20 * time.Second
)

// previewBody retains the admission slot until the controller finishes writing, including slow clients and early copy errors.
type previewBody struct {
	*bytes.Reader
	release func()
	once    sync.Once
}

func (body *previewBody) Close() error {
	body.once.Do(body.release)
	return nil
}

// OpenPreview reads only an authorized ready model, verifies content, and uses a separate memory slot with a shared native execution gate.
func (s *serviceImpl) OpenPreview(ctx context.Context, id int64, platform bool) (*Preview, error) {
	m := dao.Model.Ctx(ctx).Where(do.Model{Id: id})
	if platform {
		if _, err := s.access.Operator(ctx, "l3dp:customers:read"); err != nil {
			return nil, err
		}
	} else {
		customer, err := s.access.RegisteredCustomer(ctx)
		if err != nil {
			return nil, err
		}
		m = m.Where(do.Model{CustomerId: customer})
	}
	if id <= 0 {
		return nil, domain.Invalid()
	}
	var row *entity.Model
	if err := m.Scan(&row); err != nil {
		return nil, domain.Database(err)
	}
	if row == nil {
		return nil, domain.NotFound()
	}
	if row.ParseStatus != string(domain.Ready) || row.ArchiveStoragePath == "" {
		return nil, domain.Conflict()
	}
	var metrics Metrics
	if err := json.Unmarshal([]byte(row.BaseMetrics), &metrics); err != nil {
		return nil, domain.Database(err)
	}
	if row.SizeBytes > maxPreviewSourceBytes || metrics.Triangles > maxPreviewTriangles {
		return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
	}
	select {
	case s.previewPermit <- struct{}{}:
	default:
		return nil, bizerr.NewCode(domain.CodePreviewBusy)
	}
	retained := false
	defer func() {
		if !retained {
			<-s.previewPermit
		}
	}()
	previewCtx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	stored, err := s.storage.Get(previewCtx, storagecap.GetInput{Path: row.ArchiveStoragePath})
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if stored == nil || !stored.Found || stored.Body == nil {
		return nil, domain.Unavailable(nil)
	}
	data, err := readPreviewSource(stored.Body)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	if int64(len(data)) != row.SizeBytes || hex.EncodeToString(digest[:]) != row.Sha256 {
		return nil, domain.Conflict()
	}
	format := row.Extension
	switch geometry.Format(format) {
	case geometry.ThreeMF:
		if err := validatePreviewZip(data); err != nil {
			return nil, err
		}
	case geometry.STEP, geometry.STP:
		// CAD preview shares the existing one-native-process budget and fails fast instead of delaying paid-order calculations.
		select {
		case s.parsePermit <- struct{}{}:
		default:
			return nil, bizerr.NewCode(domain.CodePreviewBusy)
		}
		func() {
			defer func() { <-s.parsePermit }()
			data, err = geometry.PreviewSTL(previewCtx, geometry.Format(format), data, geometry.Config{WorkerCommand: s.config.WorkerCommand})
		}()
		if err != nil {
			if geometry.IsPreviewLimit(err) {
				return nil, bizerr.WrapCode(err, domain.CodePreviewTooLarge)
			}
			return nil, domain.Unavailable(err)
		}
		format = string(geometry.STL)
	case geometry.STL, geometry.OBJ:
	default:
		return nil, domain.Invalid()
	}
	if err := previewCtx.Err(); err != nil {
		return nil, domain.Unavailable(err)
	}
	retained = true
	return &Preview{Body: &previewBody{Reader: bytes.NewReader(data), release: func() { <-s.previewPermit }}, SizeBytes: int64(len(data)), Format: format, ContentType: "model/" + format, Filename: fmt.Sprintf("model-%d.%s", id, format)}, nil
}

// readPreviewSource checks actual bytes even if persisted metadata understates a source, and always closes the storage stream.
func readPreviewSource(body io.ReadCloser) ([]byte, error) {
	data, readErr := io.ReadAll(io.LimitReader(body, maxPreviewSourceBytes+1))
	closeErr := body.Close()
	if readErr != nil {
		return nil, domain.Unavailable(readErr)
	}
	if closeErr != nil {
		return nil, domain.Unavailable(closeErr)
	}
	if len(data) > maxPreviewSourceBytes {
		return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
	}
	if len(data) == 0 {
		return nil, domain.Invalid()
	}
	return data, nil
}

// validatePreviewZip bounds actual decompression and verifies each entry's CRC without interpreting SDK-private 3MF geometry.
func validatePreviewZip(data []byte) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return domain.Invalid()
	}
	if len(archive.File) > maxPreviewZipEntries {
		return bizerr.NewCode(domain.CodePreviewTooLarge)
	}
	remaining := int64(maxPreviewZipBytes)
	for _, file := range archive.File {
		if file.UncompressedSize64 > uint64(remaining) {
			return bizerr.NewCode(domain.CodePreviewTooLarge)
		}
		reader, err := file.Open()
		if err != nil {
			return domain.Invalid()
		}
		read, readErr := io.Copy(io.Discard, io.LimitReader(reader, remaining+1))
		closeErr := reader.Close()
		if read > remaining {
			return bizerr.NewCode(domain.CodePreviewTooLarge)
		}
		if readErr != nil || closeErr != nil {
			return domain.Invalid()
		}
		remaining -= read
	}
	return nil
}
