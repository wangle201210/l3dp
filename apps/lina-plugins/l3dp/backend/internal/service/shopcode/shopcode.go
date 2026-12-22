// Package shopcode generates ordinary H5 merchant QR codes and shares them only through the mapped-shop business boundary.
package shopcode

import (
	"context"
	"image"

	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// Image contains a verified carrier-independent QR bitmap, never a public bucket URL.
type Image struct {
	Bytes       []byte
	ContentType string
}

// Service reuses official file and storage capabilities instead of making a second file center.
type Service interface {
	// Generate encodes the stable H5 landing URL for an enabled shop and preserves its official file reference.
	Generate(context.Context, int64) error
	// Mine returns only the current mapped shop's QR image from its scoped business publication path.
	Mine(context.Context) (Image, error)
}

// serviceImpl stores generated bitmap publication objects under the official plugin storage namespace.
type serviceImpl struct {
	access  access.Service
	files   filecap.Service
	storage storagecap.Service
	config  Config
	badge   *image.RGBA
}

var _ Service = (*serviceImpl)(nil)

// Config contains the deployment origin; QR generation requires no WeChat credentials.
type Config struct {
	SiteURL string `json:"siteUrl"`
}

// New requires official file/storage dependencies and the configured H5 origin.
func New(a access.Service, f filecap.Service, s storagecap.Service, c Config) (Service, error) {
	if a == nil || f == nil || s == nil {
		return nil, gerror.New("shop code requires business access, official files/storage and H5 deployment configuration")
	}
	badge, err := shopBadge()
	if err != nil {
		return nil, gerror.Wrap(err, "prepare shop QR logo")
	}
	return &serviceImpl{access: a, files: f, storage: s, config: c, badge: badge}, nil
}
