// Package painting archives customer-owned painting references and resolves them only through authorized order IDs.
package painting

import (
	"context"
	"io"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Limits apply to the actual upload and the complete set of references on an order.
const (
	MaxImageBytes int64 = 5 * 1024 * 1024
	MaxImages           = 3
)

// Image contains only the validated raster bytes and the detected MIME type.
type Image struct {
	Data []byte
	Mime string
}

// Service keeps opaque image IDs internal to the upload and order placement workflow.
type Service interface {
	// Upload requires a registered customer and returns a file ID only after verifying and archiving one image.
	Upload(ctx context.Context, filename string, reader io.Reader, size int64) (string, error)
	// Validate checks up to three distinct IDs against the current uploader and private archive, rejecting the whole set on error. Empty is allowed.
	Validate(ctx context.Context, ids []string) error
	// Image resolves a one-based index for the order owner or authorized platform operator. Missing and inaccessible orders appear alike.
	Image(ctx context.Context, orderID int64, index int, platform bool) (Image, error)
}

// serviceImpl uses the same registered customer and private storage services as the rest of the plugin.
type serviceImpl struct {
	access  access.Service
	storage storagecap.Service
}

var _ Service = (*serviceImpl)(nil)

// New requires both shared owners from plugin startup.
func New(a access.Service, storage storagecap.Service) (Service, error) {
	if a == nil || storage == nil {
		return nil, gerror.New("painting references require access and storage")
	}
	return &serviceImpl{access: a, storage: storage}, nil
}
