// This file prepares the embedded build entry once while leaving asset delivery to the host's official publisher.

package h5

import (
	"io/fs"
	"strings"

	"github.com/gogf/gf/v2/encoding/gyaml"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-plugin-l3dp/backend/internal/h5url"
)

// loadPage rewrites only Vite's controlled resource references, never document base or fragment anchors.
func loadPage(files fs.FS) (string, error) {
	manifest, err := fs.ReadFile(files, "plugin.yaml")
	if err != nil {
		return "", gerror.Wrap(err, "read H5 publication manifest")
	}
	var publication struct {
		Version string `json:"version"`
	}
	if err = gyaml.DecodeTo(manifest, &publication); err != nil {
		return "", gerror.Wrap(err, "decode H5 publication manifest")
	}
	base, err := h5url.AssetBase(publication.Version)
	if err != nil {
		return "", gerror.Wrap(err, "invalid H5 publication version")
	}
	index, err := fs.ReadFile(files, "frontend/public/client/index.html")
	if err != nil {
		return "", gerror.Wrap(err, "read embedded H5 entry")
	}
	page := string(index)
	if !strings.Contains(page, `src="./assets/`) {
		return "", gerror.New("embedded H5 entry is missing its built script")
	}
	page = strings.ReplaceAll(page, `src="./assets/`, `src="`+base+`assets/`)
	return strings.ReplaceAll(page, `href="./assets/`, `href="`+base+`assets/`), nil
}
