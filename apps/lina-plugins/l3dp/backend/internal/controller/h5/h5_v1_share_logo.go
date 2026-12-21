// The public thumbnail uses the original logo and is rendered once during plugin startup.
package h5

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"net/http"

	"github.com/gogf/gf/v2/frame/g"
	"golang.org/x/image/draw"
	v1 "lina-plugin-l3dp/backend/api/h5/v1"
	"lina-plugin-l3dp/backend/internal/domain"
)

const shareLogoPath = "/x/l3dp/h5-share.png"

// shareLogo fits the full horizontal mark inside a square without cropping the lettering.
func shareLogo(files fs.FS) ([]byte, error) {
	raw, err := fs.ReadFile(files, "frontend/client/images/logo.png")
	if err != nil {
		return nil, err
	}
	original, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	const side = 320
	const inner = 300
	bounds := original.Bounds()
	longest := max(bounds.Dx(), bounds.Dy())
	w, h := inner*bounds.Dx()/longest, inner*bounds.Dy()/longest
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	box := image.Rect(0, 0, w, h).Add(image.Pt((side-w)/2, (side-h)/2))
	draw.CatmullRom.Scale(dst, box, original, bounds, draw.Over, nil)
	var out bytes.Buffer
	if err = png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ShareLogo returns only the embedded brand graphic, never a user-supplied file.
func (c *ControllerV1) ShareLogo(ctx context.Context, _ *v1.ShareLogoReq) (*v1.ShareLogoRes, error) {
	r := g.RequestFromCtx(ctx)
	if r == nil {
		return nil, domain.Invalid()
	}
	r.Response.Header().Set("Content-Type", "image/png")
	r.Response.Header().Set("Cache-Control", "public, max-age=86400")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	r.Response.WriteStatus(http.StatusOK, c.logo)
	return nil, nil
}
