// This file streams authorized preview bytes directly and releases the model service's stream admission when the request completes.

package modeling

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"lina-core/pkg/logger"
	"lina-plugin-l3dp/backend/internal/domain"
	service "lina-plugin-l3dp/backend/internal/service/modeling"
)

// Preview writes allow at least one minute and about 1 Mbps beyond that, so slow mobile links finish while a stalled
// connection still releases its stream admission.
const (
	previewWriteTimeout      = 60 * time.Second
	previewMinBytesPerSecond = 128 * 1024
)

// previewWriteDeadline scales the write budget with the declared body size.
func previewWriteDeadline(size int64) time.Duration {
	return max(previewWriteTimeout, time.Duration(size/previewMinBytesPerSecond+1)*time.Second)
}

// previewHeaders allow explicit revalidation by the H5 viewer without caching a protected response in proxies.
func previewHeaders(header http.Header, file *service.Preview) {
	header.Set("Cache-Control", "private, no-store")
	header.Set("X-L3dp-Preview-Format", file.Format)
	if file.ETag != "" {
		header.Set("Etag", file.ETag)
	}
}

// writePreview never opens a stream or emits a body when the customer's copy was validated.
func writePreview(ctx context.Context, file *service.Preview) error {
	r := g.RequestFromCtx(ctx)
	if file != nil && file.NotModified && file.ETag != "" && r != nil {
		previewHeaders(r.Response.Header(), file)
		r.Response.Status = http.StatusNotModified
		return nil
	}
	if file == nil || file.Body == nil {
		return domain.Invalid()
	}
	defer func() {
		if err := file.Body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close model preview failed: %v", err)
		}
	}()
	if r == nil {
		return domain.Invalid()
	}
	// GoFrame's RawWriter is its accounting wrapper and has no Unwrap method. Its exported embedded writer
	// exposes the original net/http ResponseWriter for deadlines; body writes still go through RawWriter below.
	writer := http.NewResponseController(r.Response.Writer.ResponseWriter)
	if err := writer.SetWriteDeadline(time.Now().Add(previewWriteDeadline(file.SizeBytes))); err != nil {
		// Unsupported writers must reject the preview rather than hold a stream admission without a deadline.
		return domain.Unavailable(gerror.Wrap(err, "model preview requires response write deadline support"))
	}
	defer func() {
		if err := writer.SetWriteDeadline(time.Time{}); err != nil {
			logger.Warningf(ctx, "l3dp clear model preview write deadline failed: %v", err)
		}
	}()
	r.Response.Header().Set("Content-Type", file.ContentType)
	r.Response.Header().Set("Content-Length", strconv.FormatInt(file.SizeBytes, 10))
	r.Response.Header().Set("Content-Disposition", "inline; filename="+file.Filename)
	previewHeaders(r.Response.Header(), file)
	r.Response.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	r.Response.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(r.Response.RawWriter(), file.Body); err != nil {
		logger.Warningf(ctx, "l3dp model preview write interrupted: %v", err)
	}
	r.ExitAll()
	return nil
}
