// This file verifies the original image once, keeps a private immutable copy and checks order ownership before serving it.

package painting

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// Bound decoded pixel allocations independently of the compressed file size.
const maxPixels = 32_000_000

// imageType derives the format from the contents before any full decode.
func imageType(data []byte) (string, string, error) {
	if len(data) == 0 || int64(len(data)) > MaxImageBytes {
		return "", "", domain.Invalid()
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return "", "", domain.Invalid()
	}
	switch format {
	case "jpeg":
		return "image/jpeg", ".jpg", nil
	case "png":
		return "image/png", ".png", nil
	default:
		return "", "", domain.Invalid()
	}
}

// validID permits only canonical 128-bit IDs as path segments.
func validID(id string) bool {
	if len(id) != 32 || id != strings.ToLower(id) {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// archivePath binds an immutable reference to its owner without exposing a public file-center URL.
func archivePath(customerID int64, id string) string {
	return "painting/" + strconv.FormatInt(customerID, 10) + "/" + id
}

// Upload validates actual bytes and decodes once to reject truncated images before any write.
func (s *serviceImpl) Upload(ctx context.Context, filename string, reader io.Reader, size int64) (string, error) {
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return "", err
	}
	if reader == nil || size < 0 || size > MaxImageBytes || len(filename) > 255 {
		return "", domain.Invalid()
	}
	data, err := io.ReadAll(io.LimitReader(reader, MaxImageBytes+1))
	if err != nil {
		return "", domain.Unavailable(err)
	}
	mime, ext, err := imageType(data)
	if err != nil {
		return "", err
	}
	claimed := strings.ToLower(filepath.Ext(filename))
	if claimed != ext && !(claimed == ".jpeg" && ext == ".jpg") {
		return "", domain.Invalid()
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return "", domain.Invalid()
	}
	var key [16]byte
	if _, err = rand.Read(key[:]); err != nil {
		return "", domain.Unavailable(err)
	}
	id := hex.EncodeToString(key[:])
	if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: archivePath(cid, id), Body: bytes.NewReader(data), Size: int64(len(data)), ContentType: mime, Overwrite: false}); err != nil {
		return "", domain.Unavailable(err)
	}
	return id, nil
}

// Validate uses a single customer-scoped archive metadata batch for the whole order.
func (s *serviceImpl) Validate(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > MaxImages {
		return domain.Invalid()
	}
	cid, err := s.access.RegisteredCustomer(ctx)
	if err != nil {
		return err
	}
	var (
		paths   = make([]string, len(ids))
		pending = make(map[string]bool, len(ids))
	)
	for i, id := range ids {
		if !validID(id) {
			return domain.Invalid()
		}
		path := archivePath(cid, id)
		if pending[path] {
			return domain.Invalid()
		}
		pending[path] = true
		paths[i] = path
	}
	batch, err := s.storage.BatchStat(ctx, storagecap.BatchStatInput{Paths: paths})
	if err != nil || batch == nil {
		return domain.Unavailable(err)
	}
	for _, obj := range batch.Objects {
		if obj != nil && obj.Size > 0 && obj.Size <= MaxImageBytes {
			delete(pending, obj.Path)
		}
	}
	if len(pending) != 0 {
		return domain.NotFound()
	}
	return nil
}

// Image selects the current order's reference by ordinal, never by a caller-supplied file ID or path.
func (s *serviceImpl) Image(ctx context.Context, orderID int64, index int, platform bool) (Image, error) {
	if orderID <= 0 || index < 1 || index > MaxImages {
		return Image{}, domain.Invalid()
	}
	scope := do.Order{Id: orderID, Painting: true}
	if platform {
		if _, err := s.access.Operator(ctx, "l3dp:orders:read"); err != nil {
			return Image{}, err
		}
	} else {
		cid, err := s.access.RegisteredCustomer(ctx)
		if err != nil {
			return Image{}, err
		}
		scope.CustomerId = cid
	}
	var (
		order *entity.Order
		ids   []string
		cols  = dao.Order.Columns()
	)
	if err := dao.Order.Ctx(ctx).Fields(cols.CustomerId, cols.PaintingFileIds).Where(scope).Scan(&order); err != nil {
		return Image{}, domain.Database(err)
	}
	if order == nil || json.Unmarshal([]byte(order.PaintingFileIds), &ids) != nil || index > len(ids) || !validID(ids[index-1]) {
		return Image{}, domain.NotFound()
	}
	return s.read(ctx, archivePath(order.CustomerId, ids[index-1]))
}

// read bounds every archive read and verifies MIME without re-decoding all pixels.
func (s *serviceImpl) read(ctx context.Context, path string) (Image, error) {
	obj, err := s.storage.Get(ctx, storagecap.GetInput{Path: path})
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	if obj == nil || !obj.Found || obj.Body == nil {
		return Image{}, domain.NotFound()
	}
	data, err := io.ReadAll(io.LimitReader(obj.Body, MaxImageBytes+1))
	closeErr := obj.Body.Close()
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	if closeErr != nil {
		return Image{}, domain.Unavailable(closeErr)
	}
	mime, _, err := imageType(data)
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	return Image{Data: data, Mime: mime}, nil
}
