// This file verifies user format correction, immutable source reuse and version races with rollback-only PostgreSQL models.

package modeling

import (
	"context"
	"crypto/sha256"
	"math/big"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// TestSourceFilenameSnapshot uses only the official source name, strips directory components, and retains the archive identity.
func TestSourceFilenameSnapshot(t *testing.T) {
	for _, name := range []string{"目录/齿轮.stl", "C:\\upload\\齿轮.stl"} {
		t.Run(name, func(t *testing.T) {
			withRecoveryModel(t, name, []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
				if model.Filename != "齿轮.stl" {
					t.Fatalf("original name leaked a directory or was inferred from file ID: %+v", model)
				}
				impl := svc.(*serviceImpl)
				impl.files = recoveryModelFiles{filename: "changed.stl", data: []byte(cubeSTL)}
				again, err := svc.Register(ctx, "another-official-file")
				if err != nil || again.ID != model.ID || again.Filename != model.Filename {
					t.Fatalf("same content changed the original archive identity/name: %+v err=%v", again, err)
				}
			})
		})
	}
}

// TestRepeatUploadRestoresSource repairs pending and ready models without recalculation or replacement.
func TestRepeatUploadRestoresSource(t *testing.T) {
	for _, status := range []domain.Status{domain.ReviewPending, domain.Ready} {
		t.Run(string(status), func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				if status == domain.Ready {
					if err := svc.Process(ctx, model.ID); err != nil {
						t.Fatal(err)
					}
				}
				before := recoveryModelRow(t, ctx, model.ID)
				objects := storage.Service.(*testStorage)
				delete(objects.data, before.ArchiveStoragePath)
				for range 2 {
					replayed, err := svc.Register(ctx, "repeated-upload")
					if err != nil || replayed.ID != model.ID || replayed.Status != string(status) {
						t.Fatalf("replayed %+v, err %v", replayed, err)
					}
				}
				after := recoveryModelRow(t, ctx, model.ID)
				if after.Version != before.Version || after.AttemptCount != before.AttemptCount || objects.puts != 2 || string(objects.data[before.ArchiveStoragePath]) != cubeSTL {
					t.Fatal("restoration changed parsing state or lost the source")
				}
				objects.data[before.ArchiveStoragePath] = []byte("other data")
				if _, err := svc.Register(ctx, "retry"); !bizerr.Is(err, domain.CodeConflict) || objects.puts != 2 {
					t.Fatalf("unexpected existing object overwritten: %v", err)
				}
			})
		})
	}
}

// TestCorrectedModelExtensionRecovers exercises the actual SDK before and after a user corrects the same source's filename.
func TestCorrectedModelExtensionRecovers(t *testing.T) {
	withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		failed := recoveryModelRow(t, ctx, model.ID)
		if failed.ParseStatus != string(domain.Failed) || failed.ParseError == "" {
			t.Fatalf("the SDK did not reject STL bytes presented as STEP: %+v", failed)
		}
		same, err := svc.Register(ctx, "same-extension")
		if err != nil || same.Status != string(domain.Failed) || recoveryModelRow(t, ctx, model.ID).Version != failed.Version {
			t.Fatalf("unchanged invalid format unexpectedly retried: %+v %v", same, err)
		}
		impl := svc.(*serviceImpl)
		impl.files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
		corrected, err := svc.Register(ctx, "corrected-owned-file")
		if err != nil || corrected.ID != model.ID || corrected.Extension != "stl" || corrected.Filename != "corrected.stl" || corrected.Status != string(domain.ReviewPending) || corrected.Error != "" {
			t.Fatalf("corrected format did not reset the original model: %+v %v", corrected, err)
		}
		pending := recoveryModelRow(t, ctx, model.ID)
		if pending.Version != failed.Version+1 || pending.SourceFileId != "corrected-owned-file" || pending.ArchiveStoragePath != failed.ArchiveStoragePath || pending.Sha256 != failed.Sha256 || pending.SizeBytes != int64(len(cubeSTL)) || pending.ParsedAt != nil || pending.LastAttemptAt != nil || pending.AttemptCount != 0 || pending.ParseVersion != "" || pending.BaseMetrics != "{}" || pending.NextActionAt == nil || pending.NextActionAt.After(time.Now()) {
			t.Fatalf("recovery lost immutable source or retained obsolete parser state: %+v", pending)
		}
		again, err := svc.Register(ctx, "duplicate-corrected-file")
		if err != nil || again.ID != model.ID || recoveryModelRow(t, ctx, model.ID).Version != pending.Version || storage.Service.(*testStorage).puts != 1 {
			t.Fatalf("recovery was not idempotent or copied the source: %+v %v", again, err)
		}
		stale, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID, Version: failed.Version - 1, ParseStatus: domain.Processing}).Data(do.Model{ParseStatus: domain.Failed, ParseError: "late old parser result"}).Update()
		if err != nil {
			t.Fatal(err)
		}
		affected, err := stale.RowsAffected()
		if err != nil || affected != 0 {
			t.Fatalf("old parser claim overwrote correction: %d %v", affected, err)
		}
		if err = svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		ready, err := svc.Get(ctx, model.ID)
		volume, valid := new(big.Rat).SetString(ready.Metrics.VolumeCM3)
		if err != nil || ready.Status != string(domain.Ready) || !valid || volume.Cmp(big.NewRat(1, 1)) != 0 || ready.Error != "" {
			t.Fatalf("corrected STL did not parse from its retained original: %+v %v", ready, err)
		}
		impl.files = recoveryModelFiles{filename: "another.step", data: []byte(cubeSTL)}
		protected, err := svc.Register(ctx, "cannot-replace-ready")
		if err != nil || protected.ID != ready.ID || protected.Extension != "stl" || protected.Filename != "corrected.stl" || protected.FileID != "corrected-owned-file" || protected.Status != string(domain.Ready) {
			t.Fatalf("ready geometry was replaced by a subsequent filename: %+v %v", protected, err)
		}
		count, err := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: failed.CustomerId}).Count()
		if err != nil || count != 1 {
			t.Fatalf("recovery duplicated the model: count=%d %v", count, err)
		}
	})
}

// TestCorrectionRemainsCustomerScoped never recovers another customer's same-digest model.
func TestCorrectionRemainsCustomerScoped(t *testing.T) {
	withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		failed := recoveryModelRow(t, ctx, model.ID)
		key, err := domain.Number("C")
		if err != nil {
			t.Fatal(err)
		}
		uid, err := strconv.ParseInt(key[len(key)-7:], 16, 32)
		if err != nil {
			t.Fatal(err)
		}
		user := 1500000000 + int(uid)
		now := time.Now().UTC()
		if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(user), RegisteredAt: &now}).Insert(); err != nil {
			t.Fatal(err)
		}
		other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: user, DataScope: 4})
		svc.(*serviceImpl).files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
		owned, err := svc.Register(other, "other-owned-file")
		if err != nil || owned.ID == model.ID || owned.Extension != "stl" {
			t.Fatalf("same digest exposed or replaced the first customer's model: %+v %v", owned, err)
		}
		if current := recoveryModelRow(t, ctx, model.ID); current.Version != failed.Version || current.Extension != "step" || current.ParseStatus != string(domain.Failed) {
			t.Fatalf("another customer corrected the first customer's failed source: %+v", current)
		}
	})
}

// TestRepeatedCorrectionKeepsWinningVersion simulates two requests that both initially observed the same failed version.
func TestRepeatedCorrectionKeepsWinningVersion(t *testing.T) {
	withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		failed := recoveryModelRow(t, ctx, model.ID)
		impl := svc.(*serviceImpl)
		impl.files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
		impl.storage = &registrationRaceStorage{Service: storage, beforeGet: func(ctx context.Context) {
			if _, err := svc.Register(ctx, "winning-corrected-file"); err != nil {
				t.Fatal(err)
			}
		}}
		out, err := svc.Register(ctx, "losing-corrected-file")
		current := recoveryModelRow(t, ctx, model.ID)
		if err != nil || out.ID != model.ID || current.Version != failed.Version+1 || current.SourceFileId != "winning-corrected-file" || current.Extension != "stl" || current.ParseStatus != string(domain.ReviewPending) || storage.Service.(*testStorage).puts != 1 {
			t.Fatalf("competing corrections overwrote the winner or duplicated source: %+v %v", current, err)
		}
	})
}

// registrationRaceStorage inserts a competing database transition after the old failed row was read but before its conditional recovery write.
type registrationRaceStorage struct {
	storagecap.Service
	beforeGet func(context.Context)
}

func (s *registrationRaceStorage) Get(ctx context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	if s.beforeGet != nil {
		run := s.beforeGet
		s.beforeGet = nil
		run(ctx)
	}
	return s.Service.Get(ctx, in)
}

// TestCorrectionCannotOverwriteNewerClaim deterministically exercises the version race in the same rollback transaction.
func TestCorrectionCannotOverwriteNewerClaim(t *testing.T) {
	for _, status := range []domain.Status{domain.Ready, domain.Processing, domain.Failed} {
		t.Run(string(status), func(t *testing.T) {
			withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				if err := svc.Process(ctx, model.ID); err != nil {
					t.Fatal(err)
				}
				failed := recoveryModelRow(t, ctx, model.ID)
				impl := svc.(*serviceImpl)
				impl.files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
				impl.storage = &registrationRaceStorage{Service: storage, beforeGet: func(ctx context.Context) {
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{Version: gdb.Raw("version + 1"), ParseStatus: status, ParseError: "newer claim"}).Update(); err != nil {
						t.Fatal(err)
					}
				}}
				out, err := svc.Register(ctx, "corrected-owned-file")
				current := recoveryModelRow(t, ctx, model.ID)
				if err != nil || out.Status != string(status) || current.Version != failed.Version+1 || current.Extension != "step" || current.SourceFileId != failed.SourceFileId || current.ParseError != "newer claim" {
					t.Fatalf("stale correction overwrote a newer transition: %+v %+v %v", out, current, err)
				}
			})
		})
	}
}

// TestCorrectionArchiveFailurePreservesModel leaves the prior terminal state intact when its source cannot be verified.
func TestCorrectionArchiveFailurePreservesModel(t *testing.T) {
	withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		failed := recoveryModelRow(t, ctx, model.ID)
		svc.(*serviceImpl).files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
		storage.readError = true
		if _, err := svc.Register(ctx, "corrected-owned-file"); !bizerr.Is(err, domain.CodeUnavailable) {
			t.Fatalf("unverified archive was accepted: %+v", err)
		}
		current := recoveryModelRow(t, ctx, model.ID)
		if current.Version != failed.Version || current.Extension != failed.Extension || current.SourceFileId != failed.SourceFileId || current.ParseStatus != string(domain.Failed) {
			t.Fatalf("archive error partially changed the model: %+v", current)
		}
	})
}

// TestCorrectionRestoresMissingSource reuses the original object key after verified source loss, without creating an orphan format copy.
func TestCorrectionRestoresMissingSource(t *testing.T) {
	withRecoveryModel(t, "mistaken.step", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		failed := recoveryModelRow(t, ctx, model.ID)
		archive := storage.Service.(*testStorage)
		delete(archive.data, failed.ArchiveStoragePath)
		svc.(*serviceImpl).files = recoveryModelFiles{filename: "corrected.stl", data: []byte(cubeSTL)}
		if _, err := svc.Register(ctx, "corrected-owned-file"); err != nil {
			t.Fatal(err)
		}
		if current := recoveryModelRow(t, ctx, model.ID); current.ArchiveStoragePath != failed.ArchiveStoragePath || len(archive.data) != 1 || sha256.Sum256(archive.data[current.ArchiveStoragePath]) != sha256.Sum256([]byte(cubeSTL)) {
			t.Fatalf("restored source changed its key or bytes: %+v", current)
		}
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		if current := recoveryModelRow(t, ctx, model.ID); current.ParseStatus != string(domain.Ready) {
			t.Fatalf("restored source did not recover: %+v", current)
		}
	})
}
