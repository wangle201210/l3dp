// This file registers and reads customer-owned models with one immutable private source per content digest.

package modeling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
	"path/filepath"
	"strings"
	"time"
)

// readSource enforces a resource budget while always closing the host-owned stream.
func readSource(r io.ReadCloser, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	closeErr := r.Close()
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if closeErr != nil {
		return nil, domain.Unavailable(closeErr)
	}
	if len(data) == 0 || int64(len(data)) > limit {
		return nil, domain.Invalid()
	}
	return data, nil
}

// Register opens a host-visible file before creating any customer-domain reference or storage object.
func (s *serviceImpl) Register(ctx context.Context, fileID string) (Model, error) {
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return Model{}, err
	}
	if strings.TrimSpace(fileID) == "" || len(fileID) > 64 {
		return Model{}, domain.Invalid()
	}
	source, err := s.files.OpenMine(ctx, filecap.FileID(fileID))
	if err != nil {
		return Model{}, err
	}
	if source == nil || source.Reader == nil {
		return Model{}, domain.NotFound()
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(source.Filename)), ".")
	data, err := readSource(source.Reader, s.config.MaxBytes)
	if err != nil {
		return Model{}, err
	}
	if !geometry.ValidFormat(extension) {
		return Model{}, domain.Invalid()
	}
	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])
	var existing *entity.Model
	if err = dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid, Sha256: hash}).Scan(&existing); err != nil {
		return Model{}, domain.Database(err)
	}
	if existing != nil {
		return modelProjection(existing)
	}
	archivePath := fmt.Sprintf("models/%d/%s/source.%s", cid, hash, extension)
	// Reentrant registration can leave a verified object before the row insert; reuse only identical bytes.
	stored, err := s.storage.Get(ctx, storagecap.GetInput{Path: archivePath})
	if err != nil {
		return Model{}, domain.Unavailable(err)
	}
	if stored != nil && stored.Found && stored.Body != nil {
		original, err := readSource(stored.Body, s.config.MaxBytes)
		if err != nil {
			return Model{}, err
		}
		if sha256.Sum256(original) != digest {
			return Model{}, domain.Conflict()
		}
	} else {
		if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: archivePath, Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: "application/octet-stream", Overwrite: false}); err != nil {
			// Another registration may have archived these exact bytes after the initial read.
			winner, readErr := s.storage.Get(ctx, storagecap.GetInput{Path: archivePath})
			if readErr != nil || winner == nil || !winner.Found || winner.Body == nil {
				return Model{}, domain.Unavailable(err)
			}
			original, readErr := readSource(winner.Body, s.config.MaxBytes)
			if readErr != nil {
				return Model{}, readErr
			}
			if sha256.Sum256(original) != digest {
				return Model{}, domain.Conflict()
			}
		}
	}
	now := time.Now().UTC()
	if _, err = dao.Model.Ctx(ctx).Data(do.Model{CustomerId: cid, SourceFileId: fileID, SizeBytes: int64(len(data)), Sha256: hash, Extension: extension, ArchiveStoragePath: archivePath, ArchivedAt: &now}).OnConflict(dao.Model.Columns().CustomerId, dao.Model.Columns().Sha256).InsertIgnore(); err != nil {
		return Model{}, domain.Database(err)
	}
	if err = dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid, Sha256: hash}).Scan(&existing); err != nil {
		return Model{}, domain.Database(err)
	}
	if existing == nil {
		return Model{}, domain.NotFound()
	}
	return modelProjection(existing)
}

// modelProjection uses decimal geometry and Unix milliseconds while keeping archive paths private.
func modelProjection(r *entity.Model) (Model, error) {
	out := Model{ID: r.Id, FileID: r.SourceFileId, SizeBytes: r.SizeBytes, Extension: r.Extension, Status: r.ParseStatus, Error: r.ParseError, CreatedAt: domain.Milli(r.CreatedAt), ParsedAt: domain.Milli(r.ParsedAt)}
	if err := json.Unmarshal([]byte(r.BaseMetrics), &out.Metrics); err != nil {
		return Model{}, domain.Database(err)
	}
	return out, nil
}

// Get injects customer ownership directly into the database query.
func (s *serviceImpl) Get(ctx context.Context, id int64) (Model, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Model{}, err
	}
	var row *entity.Model
	if err = dao.Model.Ctx(ctx).Where(do.Model{Id: id, CustomerId: cid}).Scan(&row); err != nil {
		return Model{}, domain.Database(err)
	}
	if row == nil {
		return Model{}, domain.NotFound()
	}
	return modelProjection(row)
}

// List counts and reads one bounded page without consulting files individually.
func (s *serviceImpl) List(ctx context.Context, page, pageSize int) (Page, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Page{}, err
	}
	if page < 1 || pageSize < 1 || pageSize > 100 {
		return Page{}, domain.Invalid()
	}
	var rows []*entity.Model
	m := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid})
	total, err := m.Count()
	if err != nil {
		return Page{}, domain.Database(err)
	}
	if err = m.OrderDesc("id").Page(page, pageSize).Scan(&rows); err != nil {
		return Page{}, domain.Database(err)
	}
	out := Page{Items: make([]Model, 0, len(rows)), Total: total}
	for _, row := range rows {
		item, err := modelProjection(row)
		if err != nil {
			return Page{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
