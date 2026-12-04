// This file validates platform model inspection, permission scope and manual recovery using rollback-only model fixtures.

package modeling

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// platformModelAccess delegates customer ownership and supplies explicit whole-platform test grants only.
type platformModelAccess struct{ access.Service }

func (a platformModelAccess) Operator(ctx context.Context, permission string) (string, error) {
	current := bizctxcap.CurrentFromContext(ctx)
	if current.UserID <= 0 || current.DataScope != 1 || !slices.Contains(current.Permissions, permission) {
		return "", domain.Denied()
	}
	return strconv.Itoa(current.UserID), nil
}

// TestPlatformReparseCommittedStartsImmediately proves a standalone manual action reaches real geometry without a cron tick.
func TestPlatformReparseCommittedStartsImmediately(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	fixture.service.access = platformModelAccess{Service: fixture.service.access}
	var model Model
	err := dao.Model.Transaction(fixture.ctx, func(ctx context.Context, _ gdb.TX) error {
		var err error
		model, err = fixture.service.Register(ctx, fixture.files[0])
		if err != nil {
			return err
		}
		_, err = dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{ParseStatus: domain.Failed, ParseError: "需要手动恢复", AttemptCount: 9, SourceFailureCount: 3}).Update()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	before := recoveryModelRow(t, fixture.ctx, model.ID)
	if err := fixture.service.Reparse(platformModelContext(fixture.ctx, "l3dp:orders:review"), model.ID, before.Version); err != nil {
		t.Fatal(err)
	}
	after := waitDispatchReady(t, fixture, model.ID)
	if after.AttemptCount != 1 || after.SourceFailureCount != 0 || after.Sha256 != before.Sha256 || after.ArchiveStoragePath != before.ArchiveStoragePath || fixture.storage.reads.Load() != 1 {
		t.Fatalf("manual action did not compute the original source once: %+v", after)
	}
}

// platformModelContext preserves the surrounding rollback transaction while setting the platform actor explicitly.
func platformModelContext(ctx context.Context, permissions ...string) context.Context {
	return bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 940091, DataScope: 1, Permissions: permissions})
}

// TestPlatformModelsKeepBoundedCustomerProjection verifies existence, scope and no private archive disclosure.
func TestPlatformModelsKeepBoundedCustomerProjection(t *testing.T) {
	withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
		service := svc.(*serviceImpl)
		service.access = platformModelAccess{Service: service.access}
		row := recoveryModelRow(t, ctx, model.ID)
		admin := platformModelContext(ctx, "l3dp:customers:read")
		page, err := svc.ListForCustomer(admin, row.CustomerId, 1, 1)
		if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != model.ID || page.Items[0].Version != row.Version {
			t.Fatalf("platform model page lost customer filtering or version: %+v %v", page, err)
		}
		encoded, err := json.Marshal(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"archiveStoragePath", "sha256", row.ArchiveStoragePath, row.Sha256} {
			if strings.Contains(string(encoded), private) {
				t.Fatalf("platform page leaked private model data: %s", private)
			}
		}
		if _, err := svc.ListForCustomer(ctx, row.CustomerId, 1, 20); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("ordinary customer read platform model page: %v", err)
		}
		if _, err := svc.ListForCustomer(platformModelContext(ctx, "l3dp:orders:review"), row.CustomerId, 1, 20); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("review-only operator bypassed customer read permission: %v", err)
		}
		if _, err := svc.ListForCustomer(admin, row.CustomerId, 1, 101); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("unbounded model page accepted: %v", err)
		}
		if _, err := svc.ListForCustomer(admin, 9223372036854775807, 1, 20); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatalf("missing customer did not return not found: %v", err)
		}
	})
}

// TestPlatformReparseVersionAndSources proves one explicit reset preserves immutable source identity and does not escape a caller transaction.
func TestPlatformReparseVersionAndSources(t *testing.T) {
	for _, status := range []domain.Status{domain.Failed, domain.ReviewPending} {
		t.Run(string(status), func(t *testing.T) {
			withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				service.access = platformModelAccess{Service: service.access}
				var (
					at     = time.Now().UTC()
					future = at.Add(time.Hour)
					admin  = platformModelContext(ctx, "l3dp:orders:review")
				)
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{ParseStatus: status, ParseError: "需要平台核对", ParsedAt: &at, LastAttemptAt: &at, NextActionAt: &future, AttemptCount: 12, SourceFailureCount: 3}).Update(); err != nil {
					t.Fatal(err)
				}
				before := recoveryModelRow(t, ctx, model.ID)
				if err := svc.Reparse(ctx, model.ID, before.Version); !bizerr.Is(err, domain.CodeDenied) {
					t.Fatalf("customer reset model retries: %v", err)
				}
				if err := svc.Reparse(platformModelContext(ctx, "l3dp:customers:read"), model.ID, before.Version); !bizerr.Is(err, domain.CodeDenied) {
					t.Fatalf("read-only operator reset model retries: %v", err)
				}
				if err := svc.Reparse(admin, model.ID, before.Version); err != nil {
					t.Fatal(err)
				}
				after := recoveryModelRow(t, ctx, model.ID)
				if after.ParseStatus != string(domain.ReviewPending) || after.ParseError != "" || after.AttemptCount != 0 || after.SourceFailureCount != 0 || after.Version != before.Version+1 || after.ParsedAt != nil || after.LastAttemptAt != nil || after.NextActionAt.After(time.Now().UTC()) {
					t.Fatalf("manual recovery did not reset its versioned run: %+v", after)
				}
				if after.ArchiveStoragePath != before.ArchiveStoragePath || after.Sha256 != before.Sha256 || after.SourceFileId != before.SourceFileId || after.CustomerId != before.CustomerId || len(service.parseAdmission) != 0 {
					t.Fatal("manual recovery changed original ownership/content or launched before transaction commit")
				}
				if err := svc.Reparse(admin, model.ID, before.Version); !bizerr.Is(err, domain.CodeConflict) {
					t.Fatalf("old window reset a newer parsing run: %v", err)
				}
			})
		})
	}
}

// TestPlatformReparseRejectsActiveReadyAndCleanPending prevents duplicate computation and changes to ready commercial inputs.
func TestPlatformReparseRejectsActiveReadyAndCleanPending(t *testing.T) {
	for _, status := range []domain.Status{domain.Processing, domain.Ready, domain.ReviewPending} {
		t.Run(string(status), func(t *testing.T) {
			withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				service.access = platformModelAccess{Service: service.access}
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{ParseStatus: status}).Update(); err != nil {
					t.Fatal(err)
				}
				row := recoveryModelRow(t, ctx, model.ID)
				admin := platformModelContext(ctx, "l3dp:orders:review")
				if err := svc.Reparse(admin, model.ID, row.Version); !bizerr.Is(err, domain.CodeConflict) {
					t.Fatalf("active/ready/clean pending model was reset: status=%s err=%v", status, err)
				}
				if after := recoveryModelRow(t, ctx, model.ID); after.Version != row.Version || after.ParseStatus != row.ParseStatus {
					t.Fatal("refused reset changed model state")
				}
				if err := svc.Reparse(admin, 9223372036854775807, 0); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatalf("missing model was not concealed: %v", err)
				}
			})
		})
	}
}
