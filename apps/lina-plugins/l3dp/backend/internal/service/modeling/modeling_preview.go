// This file authorizes read-only model previews and streams immutable archives or one cached CAD display mesh.
// Requests hold only a small copy buffer, so many viewers can preview concurrently; native CAD triangulation runs at most once per source.

package modeling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// Interactive preview budgets protect browsers independently from the 100 MiB upload and 500 MiB order ceilings.
// Stream admission bounds open storage connections per node; the per-viewer share keeps one account from starving others.
const (
	maxPreviewSourceBytes = 32 * 1024 * 1024
	maxPreviewTriangles   = 500_000
	maxPreviewStreams     = 64
	maxViewerStreams      = 2
	previewTimeout        = 20 * time.Second
)

// CAD display meshes are derived objects stored beside the immutable, content-addressed source archive.
const (
	cadPreviewObject  = "preview-v1.stl"
	cadPreviewRefusal = "preview-v1.refused"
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

// OpenPreview authorizes a ready model, reserves one stream and returns a body that the caller must close.
func (s *serviceImpl) OpenPreview(ctx context.Context, id int64, platform bool) (*Preview, error) {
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
	if row.ParseStatus != string(domain.Ready) || row.ArchiveStoragePath == "" {
		return nil, domain.Conflict()
	}
	if row.SizeBytes > maxPreviewSourceBytes {
		return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
	}
	format := geometry.Format(row.Extension)
	if !geometry.ValidFormat(row.Extension) {
		return nil, domain.Invalid()
	}
	cad := format == geometry.STEP || format == geometry.STP
	if !cad {
		// CAD display meshes are re-triangulated within their own budget, so only mesh sources use the measured count.
		var metrics Metrics
		if err := json.Unmarshal([]byte(row.BaseMetrics), &metrics); err != nil {
			return nil, domain.Database(err)
		}
		if metrics.Triangles > maxPreviewTriangles {
			return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
		}
	}
	release, ok := s.previewGate.acquire(viewer)
	if !ok {
		return nil, bizerr.NewCode(domain.CodePreviewBusy)
	}
	var (
		preview *Preview
		err     error
	)
	switch {
	case cad:
		preview, err = s.openCADPreview(ctx, row, release)
	case format == geometry.STL:
		preview, err = s.openSourcePreview(ctx, row, release)
	default:
		err = domain.Invalid()
	}
	if err != nil {
		release()
		return nil, err
	}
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
	return &Preview{
		Body:      &previewBody{Reader: io.LimitReader(stored.Body, row.SizeBytes), closer: stored.Body, release: release},
		SizeBytes: row.SizeBytes, Format: format, ContentType: "model/" + format, Filename: fmt.Sprintf("model-%d.%s", row.Id, format),
	}, nil
}

// openCADPreview streams the cached display mesh, generating it once when an older or interrupted parse left none.
func (s *serviceImpl) openCADPreview(ctx context.Context, row *entity.Model, release func()) (*Preview, error) {
	cached, err := s.cachedCADPreview(ctx, row)
	if err != nil {
		return nil, err
	}
	if cached == nil {
		// Generation shares the single native permit and fails fast instead of delaying paid-order calculations.
		select {
		case s.parsePermit <- struct{}{}:
		default:
			return nil, bizerr.NewCode(domain.CodePreviewBusy)
		}
		data, err := func() ([]byte, error) {
			defer func() { <-s.parsePermit }()
			return s.generateCADPreview(ctx, row)
		}()
		if err != nil {
			return nil, err
		}
		cached = &Preview{Body: io.NopCloser(bytes.NewReader(data)), SizeBytes: int64(len(data))}
	}
	format := string(geometry.STL)
	return &Preview{
		Body:      &previewBody{Reader: cached.Body, closer: cached.Body, release: release},
		SizeBytes: cached.SizeBytes, Format: format, ContentType: "model/" + format, Filename: fmt.Sprintf("model-%d.%s", row.Id, format),
	}, nil
}

// cachedCADPreview returns a stream positioned at the start of a verified cached mesh, nil when absent, or a stable refusal.
func (s *serviceImpl) cachedCADPreview(ctx context.Context, row *entity.Model) (*Preview, error) {
	stored, err := s.storage.Get(ctx, storagecap.GetInput{Path: cadPreviewPath(row, cadPreviewObject)})
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if stored == nil || !stored.Found || stored.Body == nil {
		refused, err := s.storage.Get(ctx, storagecap.GetInput{Path: cadPreviewPath(row, cadPreviewRefusal)})
		if err != nil {
			return nil, domain.Unavailable(err)
		}
		if refused != nil && refused.Found {
			if refused.Body != nil {
				closeStored(ctx, refused.Body)
			}
			return nil, bizerr.NewCode(domain.CodePreviewTooLarge)
		}
		return nil, nil
	}
	header := make([]byte, geometry.PreviewHeaderBytes)
	if _, err := io.ReadFull(stored.Body, header); err != nil {
		closeStored(ctx, stored.Body)
		return nil, domain.Unavailable(err)
	}
	size, err := geometry.PreviewSize(header, row.Sha256)
	if err != nil || (stored.Object != nil && stored.Object.Size > 0 && stored.Object.Size != size) {
		closeStored(ctx, stored.Body)
		return nil, domain.Unavailable(err)
	}
	body := io.MultiReader(bytes.NewReader(header), io.LimitReader(stored.Body, size-int64(len(header))))
	return &Preview{Body: struct {
		io.Reader
		io.Closer
	}{body, stored.Body}, SizeBytes: size}, nil
}

// generateCADPreview requires the caller to hold parsePermit. It verifies the source, runs the bounded worker once and
// persists either the mesh or a refusal marker so later viewers never repeat native work for the same content.
func (s *serviceImpl) generateCADPreview(ctx context.Context, row *entity.Model) ([]byte, error) {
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
		return nil, domain.Unavailable(domain.Conflict())
	}
	mesh, err := geometry.PreviewSTL(previewCtx, geometry.Format(row.Extension), data, geometry.Config{WorkerCommand: s.config.WorkerCommand})
	if err != nil {
		if !geometry.IsPreviewLimit(err) {
			return nil, domain.Unavailable(err)
		}
		marker := []byte("CAD preview exceeds its display budget")
		if putErr := s.putDerived(ctx, cadPreviewPath(row, cadPreviewRefusal), marker, "text/plain"); putErr != nil {
			logger.Warningf(ctx, "l3dp CAD preview refusal for model %d was not cached: %v", row.Id, putErr)
		}
		return nil, bizerr.WrapCode(err, domain.CodePreviewTooLarge)
	}
	if err := s.putDerived(ctx, cadPreviewPath(row, cadPreviewObject), mesh, "model/stl"); err != nil {
		// The verified mesh is still served; a later request regenerates once storage accepts the object.
		logger.Warningf(ctx, "l3dp CAD preview for model %d was not cached: %v", row.Id, err)
	}
	return mesh, nil
}

// prepareCADPreview runs after a successful CAD parse while the caller still holds parsePermit, so first viewers stream at once.
// Failures leave the lazy request path available and never affect parsing state, retry counters or quotation metrics.
func (s *serviceImpl) prepareCADPreview(ctx context.Context, row *entity.Model) {
	format := geometry.Format(row.Extension)
	if (format != geometry.STEP && format != geometry.STP) || row.SizeBytes > maxPreviewSourceBytes {
		return
	}
	cached, err := s.cachedCADPreview(ctx, row)
	if err != nil || cached != nil {
		if cached != nil {
			closeStored(ctx, cached.Body)
		}
		return
	}
	if _, err := s.generateCADPreview(ctx, row); err != nil && !bizerr.Is(err, domain.CodePreviewTooLarge) {
		logger.Warningf(ctx, "l3dp CAD preview for model %d will be generated on first view: %v", row.Id, err)
	}
}

// putDerived stores one immutable derived object; an existing object from a concurrent writer is equally valid.
func (s *serviceImpl) putDerived(ctx context.Context, objectPath string, data []byte, contentType string) error {
	if _, err := s.storage.Put(ctx, storagecap.PutInput{Path: objectPath, Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: contentType, Overwrite: false}); err != nil {
		existing, getErr := s.storage.Get(ctx, storagecap.GetInput{Path: objectPath})
		if getErr == nil && existing != nil && existing.Found {
			if existing.Body != nil {
				closeStored(ctx, existing.Body)
			}
			return nil
		}
		return gerror.Wrap(err, "store derived model preview")
	}
	return nil
}

// cadPreviewPath derives private object names from the content-addressed archive directory, never from user input.
func cadPreviewPath(row *entity.Model, name string) string {
	return path.Join(path.Dir(row.ArchiveStoragePath), name)
}

// closeStored releases one storage stream and records close failures without changing the caller's result.
func closeStored(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		logger.Warningf(ctx, "l3dp close stored model object failed: %v", err)
	}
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
