// These tests exercise retention in rollback-only transactions with private in-memory objects.
package modeling

import (
	"context"
	"errors"
	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"strings"
	"testing"
	"time"
)

// DeleteMany implements the host's missing-object no-op contract.
func (s *testStorage) DeleteMany(_ context.Context, in storagecap.DeleteManyInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, path := range in.Paths {
		delete(s.data, path)
	}
	return nil
}

// ageArchive sets only the fixture archive time, never a host file's retention.
func ageArchive(t *testing.T, ctx context.Context, id int64, days int) {
	t.Helper()
	at := time.Now().UTC().AddDate(0, 0, -days)
	if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).Data(do.Model{ArchivedAt: &at}).Update(); err != nil {
		t.Fatal(err)
	}
}

// TestPrivateModelRetention exercises duplicate uploads, expiry and reopening a retired digest.
func TestPrivateModelRetention(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
		impl := svc.(*serviceImpl)
		if impl.config.RetentionDays != 30 {
			t.Fatal("default retention")
		}
		impl.files = removedFiles{}
		if err := svc.Process(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		archive := storage.Service.(*testStorage)
		ageArchive(t, ctx, m.ID, 31)
		up, err := svc.Upload(ctx, "again.stl", strings.NewReader(cubeSTL), 0)
		if err != nil || archive.puts != 1 {
			t.Fatal(up, err)
		}
		if err := svc.CleanupExpired(ctx); err != nil {
			t.Fatal(err)
		}
		ageArchive(t, ctx, m.ID, 10)
		if err := svc.CleanupExpired(ctx); err != nil {
			t.Fatal(err)
		}
		if r, err := svc.Register(ctx, up.FileID); err != nil || r.ID != m.ID {
			t.Fatal(r, err)
		}
		impl.config.RetentionDays = 7
		if err := svc.CleanupExpired(ctx); err != nil {
			t.Fatal(err)
		}
		row := recoveryModelRow(t, ctx, m.ID)
		if row.ArchivedAt != nil || row.ArchiveStoragePath != "" || len(archive.data) != 0 {
			t.Fatal("archive retained", row.ArchiveStoragePath)
		}
		if _, err := svc.Get(ctx, m.ID); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatal(err)
		}
		if _, err := svc.Register(ctx, up.FileID); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatal(err)
		}
		if page, err := svc.List(ctx, 1, 10); err != nil || page.Total != 0 {
			t.Fatal(page, err)
		}
		if err := svc.CleanupExpired(ctx); err != nil {
			t.Fatal(err)
		}
		fresh, err := svc.Upload(ctx, "again.stl", strings.NewReader(cubeSTL), 0)
		if err != nil || fresh.FileID == up.FileID || len(archive.data) != 1 {
			t.Fatal(fresh, err)
		}
		if err := svc.Process(ctx, m.ID); err != nil {
			t.Fatal(err)
		}
		if r, err := svc.Register(ctx, fresh.FileID); err != nil || r.Status != string(domain.Ready) || r.ID != m.ID {
			t.Fatal(r, err)
		}
	})
}

// failingRemoval keeps its test archive intact when the provider is unavailable.
type failingRemoval struct{ storagecap.Service }

func (failingRemoval) DeleteMany(context.Context, storagecap.DeleteManyInput) error {
	return errors.New("unavailable")
}

// TestRetentionStorageRetry checks that a storage failure does not drop the reference.
func TestRetentionStorageRetry(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
		ageArchive(t, ctx, m.ID, 31)
		impl := svc.(*serviceImpl)
		impl.storage = failingRemoval{storage}
		if err := svc.CleanupExpired(ctx); err == nil || recoveryModelRow(t, ctx, m.ID).ArchivedAt == nil {
			t.Fatal("lost retry", err)
		}
		impl.storage = storage
		if err := svc.CleanupExpired(ctx); err != nil || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
			t.Fatal("retry failed", err)
		}
	})
}

// TestModelOrderRetention verifies that payments are reconciled before deletion.
func TestModelOrderRetention(t *testing.T) {
	for _, status := range []domain.Status{domain.PendingPainting, domain.PendingPayment, domain.PendingReview, domain.Cancelled, domain.Completed} {
		t.Run(string(status), func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
				ageArchive(t, ctx, m.ID, 31)
				row := recoveryModelRow(t, ctx, m.ID)
				now := time.Now().UTC()
				order := do.Order{OrderNo: row.SourceFileId, CustomerId: row.CustomerId, IdempotencyKey: row.SourceFileId, RequestHash: row.Sha256, ReceiverSnapshot: "{}", GoodsAmountFen: 100, TotalAmountFen: 100, Status: status}
				switch status {
				case domain.PendingPainting:
					order.Painting = true
				case domain.PendingPayment:
					deadline := now.Add(time.Hour)
					order.PaymentExpiresAt = &deadline
				case domain.Completed:
					factory, err := dao.Factory.Ctx(ctx).Data(do.Factory{Code: row.SourceFileId, Name: "retention", ContactName: "test", ContactPhone: "123", Address: "test"}).InsertAndGetId()
					if err != nil {
						t.Fatal(err)
					}
					old := now.AddDate(0, 0, -40)
					order.FactoryId = factory
					order.AssignedAt = &old
					order.ProductionStartedAt = &old
					order.ProductionFinishedAt = &old
					order.CompletedAt = &now
					order.ReviewStatus = domain.ReviewApproved
					order.ReviewedAt = &old
					order.ReviewedBy = "test"
					fallthrough
				case domain.PendingReview:
					order.PaidAt = &now
					order.PaidAmountFen = 100
					order.PaidGoodsAmountFen = 100
				case domain.Cancelled:
					order.CancelledAt = &now
				}
				id, err := dao.Order.Ctx(ctx).Data(order).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: row.SourceFileId, Name: "PLA", DensityGCm3: "1", PricePerGramFen: "1", PricingParams: "{}"}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := dao.OrderItem.Ctx(ctx).Data(do.OrderItem{OrderId: id, ModelId: m.ID, MaterialId: material, MaterialSnapshot: "{}", Quantity: 1, PrintSpec: "{}", EstimatedWeightG: 1, UnitAmountFen: 100, GoodsAmountFen: 100, PricingSnapshot: "{}"}).Insert(); err != nil {
					t.Fatal(err)
				}
				if status == domain.Cancelled {
					if _, err := dao.ServiceTicket.Ctx(ctx).Data(do.ServiceTicket{CustomerId: row.CustomerId, OrderId: id, TicketNo: row.SourceFileId, Kind: "after_sale", Title: "retention"}).Insert(); err != nil {
						t.Fatal(err)
					}
				}
				// The same inputs must never cause customer deletion to close an
				// unpaid order or remove a file involved in an open ticket.
				if status != domain.Completed {
					if err := svc.Delete(ctx, m.ID, row.Version); !bizerr.Is(err, domain.CodeModelInUse) {
						t.Fatalf("manual removal of protected model: %v", err)
					}
					var unchanged entity.Order
					if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).Scan(&unchanged); err != nil || unchanged.Status != string(status) || unchanged.Version != 0 || len(storage.Service.(*testStorage).data) != 1 {
						t.Fatal("manual removal changed protected records", err)
					}
				}
				if err := svc.CleanupExpired(ctx); err != nil {
					t.Fatal(err)
				}
				var got entity.Order
				if err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).Scan(&got); err != nil {
					t.Fatal(err)
				}
				if status == domain.PendingPainting {
					if got.Status != string(domain.Cancelled) || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
						t.Fatal("unquoted not cancelled", got.Status)
					}
					return
				}
				if got.Status != string(status) || recoveryModelRow(t, ctx, m.ID).ArchivedAt == nil {
					t.Fatal("protected order lost model", got.Status)
				}
				if status == domain.Cancelled {
					if _, err := dao.ServiceTicket.Ctx(ctx).Where(do.ServiceTicket{OrderId: id}).Data(do.ServiceTicket{Status: domain.Closed, ClosedAt: &now}).Update(); err != nil {
						t.Fatal(err)
					}
					if err := svc.Delete(ctx, m.ID, row.Version); err != nil || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
						t.Fatal("closed ticket prevented removal", err)
					}
					if n, err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{OrderId: id, ModelId: m.ID}).Count(); err != nil || n != 1 {
						t.Fatal("manual deletion lost history", err)
					}
				}
				if status == domain.Completed {
					past := now.AddDate(0, 0, -31)
					if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).Data(do.Order{CompletedAt: &past}).Update(); err != nil {
						t.Fatal(err)
					}
					if err := svc.CleanupExpired(ctx); err != nil || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
						t.Fatal("old completed order kept source", err)
					}
					if n, err := dao.OrderItem.Ctx(ctx).Where(do.OrderItem{OrderId: id, ModelId: m.ID}).Count(); err != nil || n != 1 {
						t.Fatal("lost order history", err)
					}
				}
				if status == domain.PendingPayment {
					if got.PaymentExpiresAt == nil || got.PaymentExpiresAt.After(time.Now()) {
						t.Fatal("deadline not shortened")
					}
					if _, err := dao.Order.Ctx(ctx).Where(do.Order{Id: id}).Data(do.Order{Status: domain.Expired}).Update(); err != nil {
						t.Fatal(err)
					}
					if err := svc.CleanupExpired(ctx); err != nil || recoveryModelRow(t, ctx, m.ID).ArchivedAt != nil {
						t.Fatal("expired order retained source", err)
					}
				}
			})
		})
	}
}

// TestRetentionSkipsBusyUpload exercises the row lock and the final eligibility
// recheck independently of the initial candidate scan.
func TestRetentionSkipsBusyUpload(t *testing.T) {
	f := newDispatchFixture(t, nil)
	model, err := f.service.Register(f.ctx, f.files[0])
	if err != nil {
		t.Fatal(err)
	}
	waitDispatchReady(t, f, model.ID)
	ageArchive(t, f.ctx, model.ID, 31)
	cutoff := time.Now().UTC().AddDate(0, 0, -30)
	err = dao.Model.Transaction(f.ctx, func(ctx context.Context, _ gdb.TX) error {
		var row *entity.Model
		if err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).LockUpdate().Scan(&row); err != nil {
			return err
		}
		other, cancel := context.WithTimeout(f.ctx, 2*time.Second)
		defer cancel()
		if err := f.service.retireBatch(other, []int64{model.ID}, cutoff); err != nil {
			return err
		}
		if row == nil || row.ArchivedAt == nil {
			return errors.New("lost upload")
		}
		_, err := f.service.Upload(ctx, "again.stl", strings.NewReader(cubeSTL), 0)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.retireBatch(f.ctx, []int64{model.ID}, cutoff); err != nil {
		t.Fatal(err)
	}
	if row := recoveryModelRow(t, f.ctx, model.ID); row.ArchivedAt == nil || row.ArchivedAt.Before(cutoff) || f.storage.puts != 1 {
		t.Fatal("stale candidate removed a fresh upload")
	}
}

// partialRemoval simulates a provider failing after deleting one of two objects.
type partialRemoval struct{ storagecap.Service }

func (s partialRemoval) DeleteMany(ctx context.Context, in storagecap.DeleteManyInput) error {
	if len(in.Paths) != 2 {
		return errors.New("expected two archive paths")
	}
	if err := s.Service.DeleteMany(ctx, storagecap.DeleteManyInput{Paths: in.Paths[:1]}); err != nil {
		return err
	}
	return errors.New("partial removal")
}

// TestRetentionPartialRemoval ensures an interrupted batch hides only missing files and retries the rest.
func TestRetentionPartialRemoval(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, m Model) {
		up, err := svc.Upload(ctx, "other.stl", strings.NewReader(cubeSTL+"\n"), 0)
		if err != nil {
			t.Fatal(err)
		}
		other, err := svc.Register(ctx, up.FileID)
		if err != nil {
			t.Fatal(err)
		}
		ageArchive(t, ctx, m.ID, 31)
		ageArchive(t, ctx, other.ID, 31)
		impl := svc.(*serviceImpl)
		impl.storage = partialRemoval{storage}
		if err := impl.retireBatch(ctx, []int64{m.ID, other.ID}, time.Now().UTC().AddDate(0, 0, -30)); err == nil {
			t.Fatal("provider failure hidden")
		}
		page, err := svc.List(ctx, 1, 10)
		if err != nil || page.Total != 1 || len(page.Items) != 1 {
			t.Fatal("expected one surviving reference", page, err)
		}
		current := recoveryModelRow(t, ctx, page.Items[0].ID)
		if _, ok := storage.Service.(*testStorage).data[current.ArchiveStoragePath]; !ok {
			t.Fatal("surviving object not found")
		}
		impl.storage = storage
		if err := svc.CleanupExpired(ctx); err != nil || len(storage.Service.(*testStorage).data) != 0 {
			t.Fatal("retry failed", err)
		}
	})
}
