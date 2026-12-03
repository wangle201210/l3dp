// This file bounds PDF reads and lock lifetimes so non-atomic storage writes cannot leak partial documents to downloads.

package documents

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// withLock keeps all content I/O inside a budget shorter than the shared lease and always reports release failures.
func (s *Store) withLock(ctx context.Context, id string, run func(context.Context) error) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	name := "sf-wb:" + id[:32]
	ticket, err := s.lock.Acquire(ctx, lockcap.AcquireInput{Name: name, Lease: 30 * time.Second})
	if err != nil {
		return domain.Unavailable(err)
	}
	if ticket == nil || !ticket.Acquired {
		return domain.Unavailable(nil)
	}
	defer func() {
		releaseContext, releaseCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer releaseCancel()
		if releaseErr := s.lock.Release(releaseContext, lockcap.ReleaseInput{Name: name, Ticket: ticket.Ticket}); releaseErr != nil {
			err = errors.Join(err, domain.Unavailable(releaseErr))
		}
	}()
	return run(ctx)
}

// read closes every storage body and distinguishes missing objects from incomplete, readable bytes eligible for write recovery.
func (s *Store) read(ctx context.Context, path string) ([]byte, bool, error) {
	object, err := s.storage.Get(ctx, storagecap.GetInput{Path: path})
	if err != nil {
		return nil, false, domain.Unavailable(err)
	}
	if object == nil {
		return nil, false, domain.Unavailable(nil)
	}
	if !object.Found {
		return nil, false, nil
	}
	if object.Body == nil {
		return nil, false, domain.Unavailable(nil)
	}
	data, readErr := io.ReadAll(io.LimitReader(object.Body, integration.MaxWaybillBytes+1))
	closeErr := object.Body.Close()
	if err = errors.Join(readErr, closeErr); err != nil {
		return nil, true, domain.Unavailable(err)
	}
	if len(data) > integration.MaxWaybillBytes {
		return nil, true, domain.Unavailable(gerror.New("waybill PDF exceeds the storage read budget"))
	}
	return data, true, nil
}

// validPDF validates the bounded complete envelope; decoding embedded PDF objects is outside the callback storage contract.
func validPDF(data []byte) bool {
	return len(data) <= integration.MaxWaybillBytes && bytes.HasPrefix(data, []byte("%PDF-")) && bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
}

// validID admits only the canonical digest emitted by Receive, never slashes, extensions or caller-supplied logical paths.
func validID(id string) bool {
	if len(id) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(id)
	return err == nil && hex.EncodeToString(decoded) == id
}

// prefix and filename derive all addresses from the trusted shipment ID and canonical document digest.
func prefix(shipmentID int64) string { return "waybills/" + strconv.FormatInt(shipmentID, 10) + "/" }

// filename contains only server-owned ASCII metadata suitable for Content-Disposition.
func filename(shipmentID int64, id string) string {
	return "waybill-" + strconv.FormatInt(shipmentID, 10) + "-" + id[:8] + ".pdf"
}
