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

	"github.com/gogf/gf/v2/database/gdb"
)

// correctedModelData retains the generated DO while allowing explicit SQL NULL for its concrete pointer time fields.
// Nil generated *time.Time fields would be omitted by GoFrame rather than clearing a previous parser attempt.
type correctedModelData struct {
	do.Model
	ParsedAt      any `orm:"parsed_at"`
	LastAttemptAt any `orm:"last_attempt_at"`
}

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
	filename := filepath.Base(strings.ReplaceAll(source.Filename, "\\", "/"))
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
		// A deduplicated row can outlive the object. Avoid downloading a healthy
		// archive on each upload. Format corrections verify the content below.
		if existing.ParseStatus != string(domain.Failed) || existing.Extension == extension {
			if err = s.restoreArchive(ctx, existing, data, digest); err != nil {
				return Model{}, err
			}
		}
		return s.recoverFailedRegistration(ctx, existing, fileID, filename, extension, data, digest)
	}
	archivePath := fmt.Sprintf("models/%d/%s/source.%s", cid, hash, extension)
	if err = s.ensureModelArchive(ctx, archivePath, data, digest); err != nil {
		return Model{}, err
	}
	now := time.Now().UTC()
	if _, err = dao.Model.Ctx(ctx).Data(do.Model{CustomerId: cid, SourceFileId: fileID, SourceFilename: filename, SizeBytes: int64(len(data)), Sha256: hash, Extension: extension, ArchiveStoragePath: archivePath, ArchivedAt: &now}).OnConflict(dao.Model.Columns().CustomerId, dao.Model.Columns().Sha256).InsertIgnore(); err != nil {
		return Model{}, domain.Database(err)
	}
	if err = dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid, Sha256: hash}).Scan(&existing); err != nil {
		return Model{}, domain.Database(err)
	}
	if existing == nil {
		return Model{}, domain.NotFound()
	}
	// A competing first upload may already have failed under a different extension.
	return s.recoverFailedRegistration(ctx, existing, fileID, filename, extension, data, digest)
}

// restoreArchive repairs missing bytes only after matching the owner's archived digest.
// A replay keeps the model identity, parse budget and any ordered specifications intact.
func (s *serviceImpl) restoreArchive(ctx context.Context, row *entity.Model, data []byte, digest [sha256.Size]byte) error {
	if row.ArchiveStoragePath == "" || row.SizeBytes != int64(len(data)) {
		return domain.Conflict()
	}
	info, err := s.storage.Stat(ctx, storagecap.StatInput{Path: row.ArchiveStoragePath})
	if err != nil || info == nil {
		return domain.Unavailable(err)
	}
	if !info.Found {
		return s.ensureModelArchive(ctx, row.ArchiveStoragePath, data, digest)
	}
	if info.Object == nil || info.Object.Size != row.SizeBytes {
		return domain.Conflict()
	}
	return nil
}

// ensureModelArchive preserves one immutable source object and verifies reentrant writes by content.
func (s *serviceImpl) ensureModelArchive(ctx context.Context, archivePath string, data []byte, digest [sha256.Size]byte) error {
	// Reentrant registration can leave a verified object before the row insert; reuse only identical bytes.
	stored, err := s.storage.Get(ctx, storagecap.GetInput{Path: archivePath})
	if err != nil {
		return domain.Unavailable(err)
	}
	if stored != nil && stored.Found && stored.Body != nil {
		original, err := readSource(stored.Body, s.config.MaxBytes)
		if err != nil {
			return err
		}
		if sha256.Sum256(original) != digest {
			return domain.Conflict()
		}
	} else {
		if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: archivePath, Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: "application/octet-stream", Overwrite: false}); err != nil {
			// Another registration may have archived these exact bytes after the initial read.
			winner, readErr := s.storage.Get(ctx, storagecap.GetInput{Path: archivePath})
			if readErr != nil || winner == nil || !winner.Found || winner.Body == nil {
				return domain.Unavailable(err)
			}
			original, readErr := readSource(winner.Body, s.config.MaxBytes)
			if readErr != nil {
				return readErr
			}
			if sha256.Sum256(original) != digest {
				return domain.Conflict()
			}
		}
	}
	return nil
}

// recoverFailedRegistration permits explicit format correction only after terminal failure.
// The content is unchanged, so the original private object remains valid regardless of its path suffix.
// A versioned write prevents competing uploads or late parser results from replacing a newer claim.
func (s *serviceImpl) recoverFailedRegistration(ctx context.Context, row *entity.Model, fileID, filename, extension string, data []byte, digest [sha256.Size]byte) (Model, error) {
	if row.ParseStatus != string(domain.Failed) || row.Extension == extension {
		return s.registeredModel(ctx, row)
	}
	archivePath := row.ArchiveStoragePath
	if archivePath == "" {
		archivePath = fmt.Sprintf("models/%d/%s/source.%s", row.CustomerId, row.Sha256, extension)
	}
	if err := s.ensureModelArchive(ctx, archivePath, data, digest); err != nil {
		return Model{}, err
	}
	now := time.Now().UTC()
	if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: row.Id, CustomerId: row.CustomerId, Sha256: row.Sha256, ParseStatus: domain.Failed, Extension: row.Extension, Version: row.Version}).Data(correctedModelData{
		Model: do.Model{
			SourceFileId: fileID, SourceFilename: filename, SizeBytes: int64(len(data)), Extension: extension,
			ArchiveStoragePath: archivePath, ArchivedAt: &now,
			ParseStatus: domain.ReviewPending, ParseVersion: "", ParseError: "", BaseMetrics: "{}",
			PreviewFileId: gdb.Raw("NULL"), AttemptCount: 0, SourceFailureCount: 0, NextActionAt: &now, Version: gdb.Raw("version + 1"),
		},
		ParsedAt: gdb.Raw("NULL"), LastAttemptAt: gdb.Raw("NULL"),
	}).Update(); err != nil {
		return Model{}, domain.Database(err)
	}
	var current *entity.Model
	if err := dao.Model.Ctx(ctx).Where(do.Model{Id: row.Id, CustomerId: row.CustomerId}).Scan(&current); err != nil {
		return Model{}, domain.Database(err)
	}
	if current == nil {
		return Model{}, domain.NotFound()
	}
	return s.registeredModel(ctx, current)
}

// modelProjection uses decimal geometry and Unix milliseconds while keeping archive paths private.
func modelProjection(r *entity.Model) (Model, error) {
	out := Model{ID: r.Id, FileID: r.SourceFileId, Filename: r.SourceFilename, SizeBytes: r.SizeBytes, Extension: r.Extension, Status: r.ParseStatus, Error: r.ParseError, CreatedAt: domain.Milli(r.CreatedAt), ParsedAt: domain.Milli(r.ParsedAt)}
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
	if err = dao.Model.Ctx(ctx).Where(do.Model{Id: id, CustomerId: cid}).WhereIn("extension", []geometry.Format{geometry.STL, geometry.STP, geometry.STEP}).Scan(&row); err != nil {
		return Model{}, domain.Database(err)
	}
	if row == nil {
		return Model{}, domain.NotFound()
	}
	return modelProjection(row)
}

// List counts and reads one bounded page without consulting files individually.
func (s *serviceImpl) List(ctx context.Context, page, pageSize int, ids ...int64) (Page, error) {
	cid, err := s.access.Customer(ctx)
	if err != nil {
		return Page{}, err
	}
	if page < 1 || pageSize < 1 || pageSize > 100 || len(ids) > 100 {
		return Page{}, domain.Invalid()
	}
	var rows []*entity.Model
	m := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: cid}).WhereIn("extension", []geometry.Format{geometry.STL, geometry.STP, geometry.STEP})
	if len(ids) > 0 {
		for _, id := range ids {
			if id <= 0 {
				return Page{}, domain.Invalid()
			}
		}
		m = m.WhereIn(dao.Model.Columns().Id, ids)
	}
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
