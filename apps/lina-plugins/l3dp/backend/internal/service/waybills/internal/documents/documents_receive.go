// This file resolves already-authenticated callback identities and converges immutable PDF writes under a shared host lock.

package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// identity retains opaque metadata only for a collision-free serialized digest, never for a filesystem path or download name.
type identity struct {
	ShipmentID   int64
	Filename     string
	TemplateCode string
	SeqNo        int
	AreaNo       int
	PageNo       int
}

// Receive accepts only complete PDFs from the authenticated protocol boundary and an unambiguous shipment match.
func (s *Store) Receive(ctx context.Context, in integration.WaybillDocument) error {
	if !validPDF(in.Content) || in.WaybillNo == "" || in.FileName == "" || in.TemplateCode == "" || in.SeqNo <= 0 || in.AreaNo <= 0 || in.PageNo <= 0 {
		return domain.Invalid()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	shipmentID, err := s.shipments.ResolveWaybill(ctx, in.WaybillNo)
	if err != nil {
		return err
	}
	if shipmentID <= 0 {
		return domain.NotFound()
	}
	encoded, err := json.Marshal(identity{shipmentID, in.FileName, in.TemplateCode, in.SeqNo, in.AreaNo, in.PageNo})
	if err != nil {
		return domain.Invalid()
	}
	var (
		digest = sha256.Sum256(encoded)
		id     = hex.EncodeToString(digest[:])
		path   = prefix(shipmentID) + id + ".pdf"
	)
	return s.withLock(ctx, id, func(ctx context.Context) error {
		existing, found, err := s.read(ctx, path)
		if err != nil {
			return err
		}
		if found && validPDF(existing) {
			if sha256.Sum256(existing) == sha256.Sum256(in.Content) {
				return nil
			}
			return domain.Conflict()
		}
		// Only a previously incomplete envelope may be repaired; complete PDFs are immutable even when the callback changes.
		_, putErr := s.storage.Put(ctx, storagecap.PutInput{Path: path, Body: bytes.NewReader(in.Content), Size: int64(len(in.Content)), ContentType: "application/pdf", Overwrite: found})
		persisted, saved, readErr := s.read(ctx, path)
		if readErr == nil && saved && validPDF(persisted) && sha256.Sum256(persisted) == sha256.Sum256(in.Content) {
			// A transport/backend error after a complete write is safe to acknowledge once the authoritative bytes are verified.
			return nil
		}
		return domain.Unavailable(errors.Join(putErr, readErr))
	})
}
