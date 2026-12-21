// Package h5 adapts the stable public entry to the current plugin H5 publication.
package h5

import (
	"github.com/gogf/gf/v2/errors/gerror"
	"io/fs"
	api "lina-plugin-l3dp/backend/api/h5"
)

// ControllerV1 serves one immutable public HTML snapshot prepared during startup.
type ControllerV1 struct {
	page string
	logo []byte
}

// NewV1 reads only the plugin's embedded publication; no filesystem or business data is read per request.
// GoFrame CLI detection marker: func NewV1(). The real constructor injects dependencies below.
func NewV1(files fs.FS, siteURL string) (api.IH5V1, error) {
	if files == nil {
		return nil, gerror.New("H5 entry requires embedded publication files")
	}
	page, err := loadPage(files)
	if err != nil {
		return nil, err
	}
	logo, err := shareLogo(files)
	if err != nil {
		return nil, err
	}
	return &ControllerV1{page: withShareMetadata(page, siteURL), logo: logo}, nil
}
