// Package shopcode generates real mini-program shop codes and shares them only through the mapped-shop business boundary.
package shopcode

import (
	"context"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// Image contains a verified carrier-independent QR bitmap, never a public bucket URL.
type Image struct {
	Bytes       []byte
	ContentType string
}

// Service reuses official file and storage capabilities instead of making a second file center.
type Service interface {
	// Generate requests a real WeChat mini-program code for an enabled shop and preserves its official file reference.
	Generate(context.Context, int64) error
	// Mine returns only the current mapped shop's QR image from its scoped business publication path.
	Mine(context.Context) (Image, error)
}

// serviceImpl stores generated bitmap publication objects under the official plugin storage namespace.
type serviceImpl struct {
	access  access.Service
	files   filecap.Service
	storage storagecap.Service
	remote  integration.Service
}

var _ Service = (*serviceImpl)(nil)

// New requires official file/storage dependencies and an already-built verified protocol client.
func New(a access.Service, f filecap.Service, s storagecap.Service, r integration.Service) (Service, error) {
	if a == nil || f == nil || s == nil || r == nil {
		return nil, gerror.New("shop code requires business access, official files/storage and WeChat protocol")
	}
	return &serviceImpl{access: a, files: f, storage: s, remote: r}, nil
}
