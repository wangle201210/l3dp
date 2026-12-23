// This file authorizes read-only model preview downloads and streams immutable source archives to client-side viewers.
// It never performs native rendering, reads or writes derived meshes, or changes geometry, retry state or commercial snapshots.

package modeling

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sync"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// Interactive previews share the upload byte ceiling. Only STL has a source triangle budget.
// Stream admission bounds open storage connections per node; the per-viewer share keeps one account from starving others.
const (
	maxPreviewTriangles = 2_000_000
	maxPreviewStreams   = 64
	maxViewerStreams    = 2
)

// previewGate is a per-node admission counter for open preview streams; it never caches geometry or authorization.
type previewGate struct {
	mu      sync.Mutex
	total   int
	viewers map[string]int
}

// newPreviewGate creates an empty admission counter.
func newPreviewGate() *previewGate {
	return &previewGate{viewers: make(map[string]int)}
}

// acquire reserves one stream for viewer and returns its idempotent release, or false when either budget is exhausted.
func (gate *previewGate) acquire(viewer string) (func(), bool) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.total >= maxPreviewStreams || gate.viewers[viewer] >= maxViewerStreams {
		return nil, false
	}
	gate.total++
	gate.viewers[viewer]++
	var once sync.Once
	return func() {
		once.Do(func() {
			gate.mu.Lock()
			defer gate.mu.Unlock()
			gate.total--
			if gate.viewers[viewer]--; gate.viewers[viewer] <= 0 {
				delete(gate.viewers, viewer)
			}
		})
	}, true
}

// previewBody closes the storage stream and releases admission exactly once, including after slow or broken clients.
type previewBody struct {
	io.Reader
	closer  io.Closer
	release func()
	once    sync.Once
}

// Close is idempotent; the release always runs even when the storage stream reports a close error.
func (body *previewBody) Close() error {
	var err error
	body.once.Do(func() {
		defer body.release()
		if body.closer != nil {
			err = body.closer.Close()
		}
	})
	return err
}

// sourceDigest accepts only canonical SHA-256 archive fingerprints for HTTP validators.
var sourceDigest = regexp.MustCompile("^[0-9a-f]{64}$")

// OpenPreview checks authorization and limits before allowing reuse of an exact customer-side copy.
func (s *serviceImpl) OpenPreview(ctx context.Context, id int64, platform bool, ifNoneMatch ...string) (*Preview, error) {
	m := dao.Model.Ctx(ctx).Where(do.Model{Id: id})
	var viewer string
	if platform {
		operator, err := s.access.Operator(ctx, "l3dp:customers:read")
		if err != nil {
			return nil, err
		}
		viewer = "operator:" + operator
	} else {
		customer, err := s.access.RegisteredCustomer(ctx)
		if err != nil {
			return nil, err
		}
		m = m.Where(do.Model{CustomerId: customer})
		viewer = fmt.Sprintf("customer:%d", customer)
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
	if row.ParseStatus != string(domain.Ready) || row.ArchivedAt == nil || row.ArchiveStoragePath == "" {
		return nil, domain.Conflict()
	}
	if row.SizeBytes > MaxUploadBytes {
		return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
	}
	format := geometry.Format(row.Extension)
	if !geometry.ValidFormat(row.Extension) {
		return nil, domain.Invalid()
	}
	cad := format == geometry.STEP || format == geometry.STP
	if !cad {
		// Only STL carries the measured source triangle count; the client triangulates CAD within its own display budget.
		var metrics Metrics
		if err := json.Unmarshal([]byte(row.BaseMetrics), &metrics); err != nil {
			return nil, domain.Database(err)
		}
		if metrics.Triangles > maxPreviewTriangles {
			return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
		}
	}
	// All nodes consult the authoritative row on every request. A hit needs neither a stream slot nor storage IO.
	var etag string
	if !platform && sourceDigest.MatchString(row.Sha256) {
		etag = `"` + row.Sha256 + `"`
		if len(ifNoneMatch) == 1 && ifNoneMatch[0] == etag {
			return &Preview{ETag: etag, Format: row.Extension, NotModified: true}, nil
		}
	}
	release, ok := s.previewGate.acquire(viewer)
	if !ok {
		return nil, bizerr.NewCode(domain.CodePreviewBusy)
	}
	preview, err := s.openSourcePreview(ctx, row, release)
	if err != nil {
		release()
		return nil, err
	}
	preview.ETag = etag
	return preview, nil
}

// openSourcePreview streams the immutable archive; its content digest was verified at registration and on every parse.
func (s *serviceImpl) openSourcePreview(ctx context.Context, row *entity.Model, release func()) (*Preview, error) {
	stored, err := s.storage.Get(ctx, storagecap.GetInput{Path: row.ArchiveStoragePath})
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if stored == nil || !stored.Found || stored.Body == nil {
		return nil, domain.Unavailable(nil)
	}
	if stored.Object != nil && stored.Object.Size > 0 && stored.Object.Size != row.SizeBytes {
		closeStored(ctx, stored.Body)
		return nil, domain.Conflict()
	}
	format := row.Extension
	contentType := "model/stl"
	if format != string(geometry.STL) {
		contentType = "model/step"
	}
	return &Preview{
		Body:      &previewBody{Reader: io.LimitReader(stored.Body, row.SizeBytes), closer: stored.Body, release: release},
		SizeBytes: row.SizeBytes, Format: format, ContentType: contentType, Filename: fmt.Sprintf("model-%d.%s", row.Id, format),
	}, nil
}

// closeStored releases one storage stream and records close failures without changing the caller's result.
func closeStored(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		logger.Warningf(ctx, "l3dp close stored model object failed: %v", err)
	}
}
