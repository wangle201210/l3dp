// This file provides authenticated self-file operations without changing management data-scope semantics.

package file

import (
	"context"

	"lina-core/internal/dao"
	"lina-core/internal/model/do"
	"lina-core/internal/model/entity"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/capmodel"
	"lina-core/pkg/plugin/capability/filecap"
)

// mineActor requires an authenticated actor; role permissions and platform bypass are irrelevant to ownership.
func (s *serviceImpl) mineActor(ctx context.Context) (bizctxcap.CurrentContext, error) {
	if s == nil || s.bizCtxSvc == nil {
		return bizctxcap.CurrentContext{}, bizerr.NewCode(CodeFileDataScopeDenied)
	}
	current := s.bizCtxSvc.Current(ctx)
	if current.UserID <= 0 || current.TenantID < 0 {
		return bizctxcap.CurrentContext{}, bizerr.NewCode(CodeFileDataScopeDenied)
	}
	return current, nil
}

// OpenMineByID applies ownership in SQL before any storage access, even for platform administrators.
func (s *serviceImpl) OpenMineByID(ctx context.Context, id int64) (*OpenOutput, error) {
	current, err := s.mineActor(ctx)
	if err != nil {
		return nil, err
	}
	if id <= 0 {
		return nil, bizerr.NewCode(CodeFileNotFound)
	}
	var row *entity.SysFile
	if err := dao.SysFile.Ctx(ctx).Where(do.SysFile{Id: id, CreatedBy: int64(current.UserID), TenantId: current.TenantID}).Scan(&row); err != nil {
		return nil, bizerr.WrapCode(err, CodeFileRecordQueryFailed)
	}
	if row == nil {
		return nil, bizerr.NewCode(CodeFileNotFound)
	}
	return s.openStoredFile(ctx, row)
}

// EnsureMineVisible proves ownership in one SQL count; role and platform bypass never widen this branch.
func (s *serviceImpl) EnsureMineVisible(ctx context.Context, ids []int64) error {
	current, err := s.mineActor(ctx)
	if err != nil {
		return err
	}
	if len(ids) > filecap.MaxEnsureVisibleFiles {
		return bizerr.NewCode(capmodel.CodeCapabilityLimitExceeded, bizerr.P("limit", filecap.MaxEnsureVisibleFiles))
	}
	for _, id := range ids {
		if id <= 0 {
			return bizerr.NewCode(CodeFileNotFound)
		}
	}
	ids = normalizeFileIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	count, err := dao.SysFile.Ctx(ctx).Where(do.SysFile{CreatedBy: int64(current.UserID), TenantId: current.TenantID}).WhereIn(dao.SysFile.Columns().Id, ids).Count()
	if err != nil {
		return bizerr.WrapCode(err, CodeFileRecordQueryFailed)
	}
	if count != len(ids) {
		return bizerr.NewCode(CodeFileNotFound)
	}
	return nil
}
