// This file generates H5 merchant QR codes and reads only the mapped merchant publication.

package shopcode

import (
	"bytes"
	"context"
	"io"
	"strconv"

	"github.com/skip2/go-qrcode"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
)

// path uses only the mapped shop and canonical host file ID. Empty fileID denotes the old fixed path.
func path(id int64, fileID string) string {
	base := "shops/" + strconv.FormatInt(id, 10) + "/qrcode"
	if fileID == "" {
		return base + ".png"
	}
	return base + "-" + fileID + ".png"
}

// validFileID ensures a host file reference cannot supply path segments.
func validFileID(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
}

// legacyBitmap verifies pre-versioning copies using their original encoding.
func (s *serviceImpl) legacyBitmap(code string) ([]byte, error) {
	target, err := h5url.Landing(s.config.SiteURL, code)
	if err != nil {
		return nil, err
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 512)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	return png, nil
}

// Generate records the file-center reference and a scoped publication copy so merchant data scope cannot expose other platform files.
func (s *serviceImpl) Generate(ctx context.Context, id int64) error {
	u, err := s.access.Operator(ctx, "l3dp:shops:write")
	if err != nil {
		return err
	}
	var row *entity.Shop
	if err = dao.Shop.Ctx(ctx).Fields("code", "qrcode_file_id").Where(do.Shop{Id: id, Status: domain.Active}).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil {
		return domain.NotFound()
	}
	png, err := s.bitmap(row.Code)
	if err != nil {
		return err
	}
	file, err := s.files.Upload(ctx, filecap.UploadInput{Filename: row.Code + ".png", BusinessScene: "other", Reader: bytes.NewReader(png), SizeBytes: int64(len(png))})
	if err != nil {
		return err
	}
	if file == nil || !validFileID(string(file.ID)) || string(file.ID) == row.QrcodeFileId {
		return domain.Unavailable(nil)
	}
	key := path(id, string(file.ID))
	if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: key, Body: bytes.NewReader(png), Size: int64(len(png)), ContentType: "image/png"}); err != nil {
		return err
	}
	// Switch only an unchanged publication. On an ambiguous database error the new version may already be live.
	result, err := dao.Shop.Ctx(ctx).Where(do.Shop{Id: id, Status: domain.Active}).
		Where("COALESCE(qrcode_file_id, '') = ?", row.QrcodeFileId).
		Data(do.Shop{QrcodeFileId: string(file.ID), UpdatedBy: u}).Update()
	if err != nil {
		return domain.Database(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		s.removeCopy(ctx, key)
		return domain.Conflict()
	}
	if validFileID(row.QrcodeFileId) {
		s.removeCopy(ctx, path(id, row.QrcodeFileId))
	}
	return nil
}

// removeCopy retires only plugin copies. File-center records may share a physical object.
func (s *serviceImpl) removeCopy(ctx context.Context, key string) {
	if err := s.storage.Delete(ctx, storagecap.DeleteInput{Path: key}); err != nil {
		logger.Warningf(ctx, "l3dp retire shop code copy %s failed: %v", key, err)
	}
}

// Mine requires the committed file ID of the mapped shop, including stopped shops with historical access.
func (s *serviceImpl) Mine(ctx context.Context) (Image, error) {
	id, err := s.access.Shop(ctx)
	if err != nil {
		return Image{}, err
	}
	row, err := publication(ctx, id)
	if err != nil {
		return Image{}, err
	}
	image, err := s.readCopy(ctx, path(id, row.QrcodeFileId))
	if !bizerr.Is(err, domain.CodeNotFound) {
		return image, err
	}
	// One replacement may have retired the old copy after the reference lookup.
	latest, err := publication(ctx, id)
	if err != nil {
		return Image{}, err
	}
	if latest.QrcodeFileId != row.QrcodeFileId {
		return s.readCopy(ctx, path(id, latest.QrcodeFileId))
	}
	// Pre-versioning objects carry no file ID. Never fall back to an unrelated or stale site URL.
	image, err = s.readCopy(ctx, path(id, ""))
	if err != nil {
		return Image{}, err
	}
	expected, err := s.legacyBitmap(row.Code)
	if err != nil || !bytes.Equal(image.Bytes, expected) {
		return Image{}, domain.NotFound()
	}
	return image, nil
}

// publication projects only the explicit publication reference and its original landing code.
func publication(ctx context.Context, id int64) (*entity.Shop, error) {
	var row *entity.Shop
	if err := dao.Shop.Ctx(ctx).Unscoped().Fields("code", "qrcode_file_id").Where(do.Shop{Id: id}).Scan(&row); err != nil {
		return nil, domain.Database(err)
	}
	if row == nil || !validFileID(row.QrcodeFileId) {
		return nil, domain.NotFound()
	}
	return row, nil
}

// readCopy applies the same bound to current and historical publication paths.
func (s *serviceImpl) readCopy(ctx context.Context, key string) (Image, error) {
	object, err := s.storage.Get(ctx, storagecap.GetInput{Path: key})
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	if object == nil || !object.Found || object.Body == nil {
		return Image{}, domain.NotFound()
	}
	defer func() {
		if err := object.Body.Close(); err != nil {
			logger.Warningf(ctx, "l3dp close shop code stream failed: %v", err)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(object.Body, 2*1024*1024+1))
	if err != nil {
		return Image{}, domain.Unavailable(err)
	}
	if len(data) > 2*1024*1024 {
		return Image{}, domain.Invalid()
	}
	contentType := "image/png"
	if object.Object != nil && object.Object.ContentType != "" {
		contentType = object.Object.ContentType
	}
	return Image{Bytes: data, ContentType: contentType}, nil
}
