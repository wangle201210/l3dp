// Package waybills stores authenticated SF PDF documents in private host storage and exposes only platform-authorized files.
// The internal document component owns bounded I/O and shared locking; no file-center records, queues or local caches are created.
package waybills

import (
	"context"

	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/waybills/internal/documents"
)

// File exposes a safe PDF identity and metadata without the private storage path.
type File = documents.File

// Page contains one bounded metadata page and the host's opaque continuation cursor.
type Page = documents.Page

// Download contains a complete validated PDF snapshot; the caller must close Body.
type Download = documents.Download

// Service persists only verified callbacks and reuses shipment visibility for every platform read.
type Service interface {
	// Receive resolves an already-authenticated carrier waybill, then serializes idempotent writes under the shared host lock.
	// Missing/ambiguous shipments are rejected; a different complete PDF conflicts and transient storage/lock failures require retry.
	Receive(ctx context.Context, in integration.WaybillDocument) error
	// List authorizes the order through logistics.Platform and lists only its latest shipment's files, with limit clamped to 1..100.
	// Cursor is an opaque host token; an order without a shipment returns an empty page and storage failures return unavailable.
	List(ctx context.Context, orderID int64, cursor string, limit int) (Page, error)
	// Open authorizes the order and reads one lowercase 64-hex file ID under the shared lock into a bounded immutable snapshot.
	// Missing files return not found; incomplete PDFs and transient lock/storage failures return unavailable, never partial content.
	Open(ctx context.Context, orderID int64, id string) (Download, error)
}

// serviceImpl delegates to one document store using the caller's exact startup-owned dependencies.
type serviceImpl struct{ *documents.Store }

var _ Service = (*serviceImpl)(nil)

// New requires the existing shipment authority and the same plugin-scoped host storage and lock services used by the runtime.
func New(shipments logistics.Service, storage storagecap.Service, lock lockcap.Service) (Service, error) {
	store, err := documents.New(shipments, storage, lock)
	if err != nil {
		return nil, err
	}
	return &serviceImpl{Store: store}, nil
}
