// Render the same branded PNG for the platform file and the merchant's download.
package shopcode

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"github.com/skip2/go-qrcode"
	"golang.org/x/image/draw"
	"golang.org/x/image/vector"
	assets "lina-plugin-l3dp"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
)

const (
	codeSize  = 512
	badgeSize = 106
)

// shopBadge prepares one immutable full-color badge at startup from the H5 logo.
func shopBadge() (*image.RGBA, error) {
	file, err := assets.EmbeddedFiles.ReadFile("frontend/client/images/logo.png")
	if err != nil {
		return nil, err
	}
	logo, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, err
	}
	badge := image.NewRGBA(image.Rect(0, 0, badgeSize, badgeSize))
	// The outer white rim separates the thin outline from adjacent black modules.
	roundedSquare(badge, 0, 16, color.White)
	roundedSquare(badge, 4, 12, color.RGBA{R: 212, G: 216, B: 221, A: 255})
	roundedSquare(badge, 5, 11, color.White)
	const width = badgeSize - 20
	height := width * logo.Bounds().Dy() / logo.Bounds().Dx()
	bounds := image.Rect(0, 0, width, height).Add(image.Pt((badgeSize-width)/2, (badgeSize-height)/2))
	draw.CatmullRom.Scale(badge, bounds, logo, logo.Bounds(), draw.Over, nil)
	return badge, nil
}

func roundedSquare(dst *image.RGBA, inset, radius float32, fill color.Color) {
	edge := float32(badgeSize) - inset
	r := vector.NewRasterizer(badgeSize, badgeSize)
	r.MoveTo(inset+radius, inset)
	r.LineTo(edge-radius, inset)
	r.QuadTo(edge, inset, edge, inset+radius)
	r.LineTo(edge, edge-radius)
	r.QuadTo(edge, edge, edge-radius, edge)
	r.LineTo(inset+radius, edge)
	r.QuadTo(inset, edge, inset, edge-radius)
	r.LineTo(inset, inset+radius)
	r.QuadTo(inset, inset, inset+radius, inset)
	r.ClosePath()
	r.Draw(dst, dst.Bounds(), image.NewUniform(fill), image.Point{})
}

// bitmap keeps the encoder's four-module white quiet zone and reserves high error correction for the badge.
func (s *serviceImpl) bitmap(code string) ([]byte, error) {
	target, err := h5url.Landing(s.config.SiteURL, code)
	if err != nil {
		return nil, err
	}
	qr, err := qrcode.New(target, qrcode.Highest)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	dst := image.NewRGBA(image.Rect(0, 0, codeSize, codeSize))
	// Dense symbols have smaller quiet zones in pixels. Keep a little extra white at the edge.
	inset := 0
	if qr.VersionNumber >= 7 {
		inset = 2
	}
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds().Inset(inset), qr.Image(codeSize-2*inset), image.Point{}, draw.Src)
	offset := (codeSize - badgeSize) / 2
	draw.Draw(dst, s.badge.Bounds().Add(image.Pt(offset, offset)), s.badge, image.Point{}, draw.Over)
	var out bytes.Buffer
	if err = png.Encode(&out, dst); err != nil {
		return nil, domain.Unavailable(err)
	}
	return out.Bytes(), nil
}
