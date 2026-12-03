// This file authorizes the latest shipment before bounded metadata listing or locked complete-PDF downloads.

package documents

import (
	"bytes"
	"context"
	"io"
	"strings"
	"time"

	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/ordering"
)

// List makes one authorized shipment read and one bounded cursor listing, with no per-file content or metadata queries.
func (s *Store) List(ctx context.Context, orderID int64, cursor string, limit int) (Page, error) {
	detail, err := s.shipments.Get(ctx, orderID, ordering.Platform)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: []File{}}
	if detail.Shipment.ID <= 0 {
		return page, nil
	}
	var (
		pathPrefix = prefix(detail.Shipment.ID)
		bound      = min(max(limit, 1), 100)
	)
	objects, err := s.storage.ListCursor(ctx, storagecap.ListCursorInput{Prefix: pathPrefix, Cursor: cursor, Limit: bound})
	if err != nil {
		return Page{}, domain.Unavailable(err)
	}
	if objects == nil || len(objects.Objects) > bound {
		return Page{}, domain.Unavailable(nil)
	}
	for _, object := range objects.Objects {
		if object == nil || !strings.HasPrefix(object.Path, pathPrefix) || !strings.HasSuffix(object.Path, ".pdf") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(object.Path, pathPrefix), ".pdf")
		if !validID(id) {
			continue
		}
		updated := int64(0)
		if object.UpdatedAt != nil {
			updated = object.UpdatedAt.UnixMilli()
		}
		page.Items = append(page.Items, File{ID: id, Filename: filename(detail.Shipment.ID, id), SizeBytes: object.Size, UpdatedAt: updated})
	}
	page.NextCursor = objects.NextCursor
	return page, nil
}

// Open reads a complete snapshot under the same distributed lock as Receive, then releases it before exposing the memory reader.
func (s *Store) Open(ctx context.Context, orderID int64, id string) (Download, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	detail, err := s.shipments.Get(ctx, orderID, ordering.Platform)
	if err != nil {
		return Download{}, err
	}
	if detail.Shipment.ID <= 0 {
		return Download{}, domain.NotFound()
	}
	if !validID(id) {
		return Download{}, domain.Invalid()
	}
	var data []byte
	err = s.withLock(ctx, id, func(ctx context.Context) error {
		var found bool
		data, found, err = s.read(ctx, prefix(detail.Shipment.ID)+id+".pdf")
		if err != nil {
			return err
		}
		if !found {
			return domain.NotFound()
		}
		if !validPDF(data) {
			return domain.Unavailable(nil)
		}
		return nil
	})
	if err != nil {
		return Download{}, err
	}
	return Download{Body: io.NopCloser(bytes.NewReader(data)), Filename: filename(detail.Shipment.ID, id), SizeBytes: int64(len(data))}, nil
}
