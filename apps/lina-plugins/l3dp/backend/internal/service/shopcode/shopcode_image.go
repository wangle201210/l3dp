// This file generates H5 merchant QR codes and reads only the mapped merchant publication.

package shopcode

import (
	"bytes"
	"context"
	"github.com/skip2/go-qrcode"
	"io"
	"lina-core/pkg/logger"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"strconv"
)

// path is derived solely from an authorized database shop identifier.
func path(id int64) string { return "shops/" + strconv.FormatInt(id, 10) + "/qrcode.png" }

// Generate records the file-center reference and a scoped publication copy so merchant data scope cannot expose other platform files.
func (s *serviceImpl) Generate(ctx context.Context, id int64) error {
	u, err := s.access.Operator(ctx, "l3dp:shops:write")
	if err != nil {
		return err
	}
	var row *entity.Shop
	if err = dao.Shop.Ctx(ctx).Where(do.Shop{Id: id, Status: domain.Active}).Scan(&row); err != nil {
		return domain.Database(err)
	}
	if row == nil {
		return domain.NotFound()
	}
	target, err := h5url.Landing(s.config.SiteURL, row.Code)
	if err != nil {
		return err
	}
	png, err := qrcode.Encode(target, qrcode.Medium, 512)
	if err != nil {
		return domain.Unavailable(err)
	}
	file, err := s.files.Upload(ctx, filecap.UploadInput{Filename: row.Code + ".png", BusinessScene: "other", Reader: bytes.NewReader(png), SizeBytes: int64(len(png))})
	if err != nil {
		return err
	}
	if _, err = s.storage.Put(ctx, storagecap.PutInput{Path: path(id), Body: bytes.NewReader(png), Size: int64(len(png)), ContentType: "image/png", Overwrite: true}); err != nil {
		return err
	}
	// The shop may have been disabled or removed while the file was being published.
	result, err := dao.Shop.Ctx(ctx).Where(do.Shop{Id: id, Status: domain.Active}).Data(do.Shop{QrcodeFileId: string(file.ID), UpdatedBy: u}).Update()
	if err != nil {
		return domain.Database(err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return domain.Database(err)
	}
	if n != 1 {
		return domain.Conflict()
	}
	return nil
}

// Mine checks merchant mapping before opening the one server-derived publication path.
func (s *serviceImpl) Mine(ctx context.Context) (Image, error) {
	id, err := s.access.Shop(ctx)
	if err != nil {
		return Image{}, err
	}
	object, err := s.storage.Get(ctx, storagecap.GetInput{Path: path(id)})
	if err != nil {
		return Image{}, err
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
