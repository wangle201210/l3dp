// This file proves no-role self-file reads cannot widen management, tenant or uploader boundaries.

package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"lina-core/internal/dao"
	"lina-core/internal/model/do"
	"lina-core/internal/service/bizctx"
	"lina-core/internal/service/config"
	"lina-core/internal/service/datascope"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/filecap"
)

// mineTestConfig makes upload budget self-contained without modifying global host settings.
type mineTestConfig struct{ config.Service }

func (mineTestConfig) GetUploadMaxSize(context.Context) (int64, error) { return 1, nil }

// mineDeniedScope models the actual no-role result for ordinary management reads.
type mineDeniedScope struct{ datascope.Service }

func (mineDeniedScope) EnsureRowsVisible(context.Context, *gdb.Model, string, int) error {
	return bizerr.NewCode(datascope.CodeDataScopeDenied)
}

// TestMineFileIsolation uses real PostgreSQL but always rolls back fixture metadata.
func TestMineFileIsolation(t *testing.T) {
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"}}); err != nil {
		t.Fatal(err)
	}
	storage := &fileCapabilityTestStorage{putContent: "self-file-regression-content"}
	owner := &serviceImpl{configSvc: mineTestConfig{}, storage: storage, bizCtxSvc: bizctx.New(), scopeSvc: mineDeniedScope{}}
	files := NewCapabilityAdapter(owner, nil)
	schema, err := os.ReadFile("../../../manifest/sql/003-file-storage.sql")
	if err != nil {
		t.Fatal(err)
	}
	rollback := gerror.New("rollback self-file fixture")
	err = dao.SysFile.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		if _, err := dao.SysFile.DB().Exec(ctx, string(schema)); err != nil {
			return err
		}
		t.Run("owned content and management isolation", func(t *testing.T) {
			mine := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 710201})
			body := []byte("self-file-regression-content")
			uploaded, err := files.Upload(mine, filecap.UploadInput{Filename: "part.obj", Reader: bytes.NewReader(body), SizeBytes: int64(len(body))})
			if err != nil {
				t.Fatal(err)
			}
			id, err := strconv.ParseInt(string(uploaded.ID), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			var ownership struct {
				CreatedBy int64
				TenantId  int
			}
			if err := dao.SysFile.Ctx(ctx).Fields(dao.SysFile.Columns().CreatedBy, dao.SysFile.Columns().TenantId).Where(do.SysFile{Id: id}).Scan(&ownership); err != nil {
				t.Fatal(err)
			}
			if ownership.CreatedBy != 710201 || ownership.TenantId != 0 {
				t.Fatalf("upload ownership was not host-derived: %+v", ownership)
			}
			if err := files.EnsureMineVisible(mine, []filecap.FileID{uploaded.ID, uploaded.ID}); err != nil {
				t.Fatal("owned metadata batch denied", err)
			}
			if err := files.EnsureMineVisible(mine, []filecap.FileID{uploaded.ID, "9223372036854775807"}); !bizerr.Is(err, CodeFileNotFound) {
				t.Fatal("mixed owned and invisible batch was accepted", err)
			}
			tooMany := make([]filecap.FileID, filecap.MaxEnsureVisibleFiles+1)
			if err := files.EnsureMineVisible(mine, tooMany); err == nil {
				t.Fatal("oversized metadata batch accepted")
			}
			opened, err := files.OpenMine(mine, uploaded.ID)
			if err != nil {
				t.Fatal("no-role self read rejected", err)
			}
			got, readErr := io.ReadAll(opened.Reader)
			closeErr := opened.Reader.Close()
			if readErr != nil || closeErr != nil || !bytes.Equal(got, body) {
				t.Fatalf("content mismatch: %q %v %v", got, readErr, closeErr)
			}
			if _, err := files.Open(mine, uploaded.ID); !bizerr.Is(err, CodeFileDataScopeDenied) {
				t.Fatal("generic management read widened", err)
			}
			others := []bizctxcap.CurrentContext{{UserID: 710202}, {UserID: 710201, TenantID: 7}, {UserID: 710202, IsSuperAdmin: true, DataScope: 1, PlatformBypass: true}}
			for _, actor := range others {
				scoped := bizctxcap.WithCurrentContext(ctx, actor)
				if err := files.EnsureMineVisible(scoped, []filecap.FileID{uploaded.ID}); !bizerr.Is(err, CodeFileNotFound) {
					t.Fatalf("metadata actor escaped self scope %+v: %v", actor, err)
				}
				if _, err := files.OpenMine(scoped, uploaded.ID); !bizerr.Is(err, CodeFileNotFound) {
					t.Fatalf("actor escaped self scope %+v: %v", actor, err)
				}
			}
			if _, err := files.OpenMine(ctx, uploaded.ID); !bizerr.Is(err, CodeFileDataScopeDenied) {
				t.Fatal("anonymous read accepted", err)
			}
			if _, err := dao.SysFile.Ctx(ctx).Where(do.SysFile{Id: id}).Delete(); err != nil {
				t.Fatal(err)
			}
			if err := files.EnsureMineVisible(mine, []filecap.FileID{uploaded.ID}); !bizerr.Is(err, CodeFileNotFound) {
				t.Fatal("deleted metadata exposed", err)
			}
			if _, err := files.OpenMine(mine, uploaded.ID); !bizerr.Is(err, CodeFileNotFound) {
				t.Fatal("deleted own file exposed", err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
