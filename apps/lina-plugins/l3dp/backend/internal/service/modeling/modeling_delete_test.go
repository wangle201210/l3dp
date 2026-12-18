// These tests cover owner and version checks on customer-initiated removal.

package modeling

import (
	"context"
	"strconv"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// TestDeleteGuards verifies another registered customer cannot probe or remove a model.
func TestDeleteGuards(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
		if err := svc.Process(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		current, err := svc.Get(ctx, m.ID)
		if err != nil || current.Version == m.Version {
			t.Fatal("missing version", err)
		}
		otherID := bizctxcap.CurrentFromContext(ctx).UserID + 500000000
		now := time.Now().UTC()
		if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(otherID), RegisteredAt: &now}).Insert(); err != nil {
			t.Fatal(err)
		}
		other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: otherID, DataScope: 4})
		if err := svc.Delete(other, m.ID, current.Version); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatal("cross-customer deletion", err)
		}
		if err := svc.Delete(ctx, m.ID, m.Version); !bizerr.Is(err, domain.CodeConflict) {
			t.Fatal("stale version", err)
		}
		if _, err := svc.Get(ctx, m.ID); err != nil || len(storage.Service.(*testStorage).data) != 1 {
			t.Fatal("lost archive", err)
		}
	})
}

// TestDeleteAndReupload exercises deletion of ready, queued and failed archives,
// storage rollback and stale requests after a later re-upload of the same bytes.
func TestDeleteAndReupload(t *testing.T) {
	for _, state := range []domain.Status{domain.Ready, domain.ReviewPending, domain.Failed, domain.Processing} {
		t.Run(string(state), func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: m.ID}).Data(do.Model{ParseStatus: state}).Update(); err != nil {
					t.Fatal(err)
				}
				impl := svc.(*serviceImpl)
				archive := storage.Service.(*testStorage)
				if state == domain.Processing {
					if err := svc.Delete(ctx, m.ID, m.Version); !bizerr.Is(err, domain.CodeConflict) || len(archive.data) != 1 {
						t.Fatal("active parse lost source", err)
					}
					return
				}
				impl.storage = failingRemoval{storage}
				if err := svc.Delete(ctx, m.ID, m.Version); !bizerr.Is(err, domain.CodeUnavailable) || recoveryModelRow(t, ctx, m.ID).ArchivedAt == nil {
					t.Fatal("lost retry", err)
				}
				impl.storage = storage
				if err := svc.Delete(ctx, m.ID, m.Version); err != nil {
					t.Fatal(err)
				}
				if len(archive.data) != 0 || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
					t.Fatal("source retained")
				}
				if page, err := svc.List(ctx, 1, 10); err != nil || page.Total != 0 {
					t.Fatal(page, err)
				}
				if _, err := svc.Get(ctx, m.ID); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatal("deleted model visible", err)
				}
				if err := svc.Process(ctx, m.ID); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatal("queued parse revived model", err)
				}
				if err := svc.Delete(ctx, m.ID, m.Version); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatal("repeated delete", err)
				}
				restored, err := svc.Register(ctx, "reupload")
				if err != nil || restored.ID != m.ID || restored.Version <= m.Version || restored.Status != string(domain.ReviewPending) {
					t.Fatal(restored, err)
				}
				if err := svc.Delete(ctx, m.ID, m.Version); !bizerr.Is(err, domain.CodeConflict) || len(archive.data) != 1 {
					t.Fatal("stale delete", err)
				}
			})
		})
	}
}
