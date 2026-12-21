// This file validates bounded raster uploads and publishes only the current contact card's plugin-private image copy.

package accountmanager

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
)

// Image ceilings prevent tiny encoded files declaring pathological bitmap dimensions.
const (
	maxImageSide   = 4096
	maxImagePixels = 16000000
	imagePrefix    = "account-manager/"
)

// path keeps the existing qrcodes directory and separates avatars from it.
func (kind ImageKind) path(id string) string {
	return imagePrefix + string(kind) + "s/" + id
}

// validFileID permits only canonical official numeric identifiers, never a logical object path.
func validFileID(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

// validateImage checks actual bytes and dimensions without allocating full pixels on every customer GET.
func validateImage(data []byte) (string, string, error) {
	if len(data) == 0 || int64(len(data)) > MaxImageBytes {
		return "", "", domain.Invalid()
	}
	mime := http.DetectContentType(data)
	var extension string
	switch mime {
	case "image/png":
		extension = "png"
	case "image/jpeg":
		extension = "jpg"
	case "image/webp":
		extension = "webp"
	default:
		return "", "", domain.Invalid()
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > maxImageSide || config.Height > maxImageSide || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return "", "", domain.Invalid()
	}
	if (format == "png" && extension != "png") || (format == "jpeg" && extension != "jpg") || (format == "webp" && extension != "webp") {
		return "", "", domain.Invalid()
	}
	return mime, extension, nil
}

// Upload does not publish anything: it stores a new immutable candidate; only a successful versioned config update selects it.
func (s *serviceImpl) Upload(ctx context.Context, kind ImageKind, filename string, reader io.Reader, size int64) (string, error) {
	if _, err := s.access.Operator(ctx, writePermission); err != nil {
		return "", err
	}
	if (kind != Avatar && kind != QRCode) || reader == nil || size < 0 || size > MaxImageBytes || len(filename) > 255 {
		return "", domain.Invalid()
	}
	data, err := io.ReadAll(io.LimitReader(reader, MaxImageBytes+1))
	if err != nil {
		return "", domain.Unavailable(err)
	}
	mime, extension, err := validateImage(data)
	if err != nil {
		return "", err
	}
	// Full decoding happens once before the immutable candidate is written, after pixel budgets pass.
	// Customer reads only sniff/check the verified publication rather than allocating its full pixel buffer again.
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return "", domain.Invalid()
	}
	claimed := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if claimed == "jpeg" {
		claimed = "jpg"
	}
	if claimed != extension {
		return "", domain.Invalid()
	}
	file, err := s.files.Upload(ctx, filecap.UploadInput{Filename: "account-manager-" + string(kind) + "." + extension, BusinessScene: "other", Reader: bytes.NewReader(data), SizeBytes: int64(len(data))})
	if err != nil {
		return "", err
	}
	if file == nil || !validFileID(string(file.ID)) {
		return "", domain.Unavailable(nil)
	}
	if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: kind.path(string(file.ID)), Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: mime, Overwrite: false}); err != nil {
		return "", domain.Unavailable(err)
	}
	return string(file.ID), nil
}

// readImage reads only a fixed server-derived candidate path, revalidating actual bytes instead of trusting stored MIME metadata.
func (s *serviceImpl) readImage(ctx context.Context, kind ImageKind, id string) (Image, error) {
	if (kind != Avatar && kind != QRCode) || !validFileID(id) {
		return Image{}, domain.NotFound()
	}
	object, err := s.storage.Get(ctx, storagecap.GetInput{Path: kind.path(id)})
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	if object == nil || !object.Found || object.Body == nil {
		return Image{}, domain.NotFound()
	}
	defer func() {
		if err := object.Body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close account manager image failed: %v", err)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(object.Body, MaxImageBytes+1))
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	mime, _, err := validateImage(data)
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	return Image{Bytes: data, ContentType: mime}, nil
}

// PublishedImage has no file-ID argument; an ordinary customer can only obtain the currently configured contact image.
func (s *serviceImpl) PublishedImage(ctx context.Context, kind ImageKind, platform bool) (Image, error) {
	if platform {
		if _, err := s.access.Operator(ctx, readPermission); err != nil {
			return Image{}, err
		}
	} else {
		if _, err := s.access.Customer(ctx); err != nil {
			return Image{}, err
		}
	}
	m, err := s.load(ctx)
	if err != nil {
		return Image{}, err
	}
	switch kind {
	case Avatar:
		return s.readImage(ctx, Avatar, m.AvatarFileID)
	case QRCode:
		return s.readImage(ctx, QRCode, m.QrcodeFileID)
	default:
		return Image{}, domain.Invalid()
	}
}
