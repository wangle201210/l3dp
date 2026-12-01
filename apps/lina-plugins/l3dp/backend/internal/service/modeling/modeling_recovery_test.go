// This file verifies recoverable infrastructure failures and permanent source rejection using rollback-only PostgreSQL models.
// Runtime subprocess substitutes never return geometry; successful recovery is measured from the actual native cube source.

package modeling

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// recoveryModelFiles supplies each test's original bytes through the same public host capability used by registration.
type recoveryModelFiles struct {
	filecap.Service
	filename string
	data     []byte
}

func (f recoveryModelFiles) Open(context.Context, filecap.FileID) (*filecap.FileContent, error) {
	return &filecap.FileContent{Filename: f.filename, Reader: io.NopCloser(bytes.NewReader(f.data)), SizeBytes: int64(len(f.data))}, nil
}

func (f recoveryModelFiles) OpenMine(ctx context.Context, id filecap.FileID) (*filecap.FileContent, error) {
	return f.Open(ctx, id)
}

// recoveryModelStorage explicitly fails reads while still allowing registration to archive through the injected owner.
type recoveryModelStorage struct {
	storagecap.Service
	readError bool
}

func (s *recoveryModelStorage) Get(ctx context.Context, input storagecap.GetInput) (*storagecap.GetOutput, error) {
	if s.readError {
		return nil, gerror.New("temporary test storage outage")
	}
	return s.Service.Get(ctx, input)
}

// withRecoveryModel guarantees rollback after Fatal and restores the test database configuration.
func withRecoveryModel(t *testing.T, filename string, body []byte, config Config, run func(*testing.T, context.Context, Service, *recoveryModelStorage, Model)) {
	t.Helper()
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	original := slices.Clone(gdb.GetConfig("default"))
	t.Cleanup(func() {
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	actor, err := access.New(testBiz{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	archive := &testStorage{data: make(map[string][]byte)}
	storage := &recoveryModelStorage{Service: archive}
	if config.ParseTimeout == 0 && len(config.WorkerCommand) == 0 {
		config.WorkerCommand = modelTestWorker(t)
	}
	svc, err := New(actor, recoveryModelFiles{filename: filename, data: body}, storage, testPricing{}, config)
	if err != nil {
		t.Fatal(err)
	}
	key, err := domain.Number("M")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.ParseInt(key[len(key)-7:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 1000000000 + int(uid), DataScope: 4})
	rollback := gerror.New("rollback model runtime recovery fixture")
	err = dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("rollback-only", func(t *testing.T) {
			registeredAt := time.Now().UTC()
			if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(1000000000 + int(uid)), RegisteredAt: &registeredAt}).Insert(); err != nil {
				t.Fatal(err)
			}
			model, err := svc.Register(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			run(t, ctx, svc, storage, model)
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// recoveryModelRow reads actual persisted state without relying only on the public projection's error text.
func recoveryModelRow(t *testing.T, ctx context.Context, id int64) *entity.Model {
	t.Helper()
	var row *entity.Model
	if err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if row == nil {
		t.Fatal("model disappeared from its rollback fixture")
	}
	return row
}

// TestTemporaryModelStorageFailureRecovers proves an outage preserves the original archive, schedules bounded retry and later measures real geometry.
func TestTemporaryModelStorageFailureRecovers(t *testing.T) {
	withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		storage.readError = true
		if err := svc.Process(ctx, model.ID); !bizerr.Is(err, domain.CodeUnavailable) {
			t.Fatalf("storage outage must be recoverable: %+v", err)
		}
		pending := recoveryModelRow(t, ctx, model.ID)
		if pending.ParseStatus != string(domain.ReviewPending) || pending.NextActionAt == nil || !pending.NextActionAt.After(time.Now()) || pending.NextActionAt.After(time.Now().Add(16*time.Minute)) || pending.ParseError == "" || pending.ParsedAt != nil {
			t.Fatalf("outage became permanent or lost retry information: %+v", pending)
		}
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatalf("not-yet-due retry should do no external work: %v", err)
		}
		if unchanged := recoveryModelRow(t, ctx, model.ID); unchanged.AttemptCount != 1 {
			t.Fatalf("retry ignored its due time: %+v", unchanged)
		}
		storage.readError = false
		past := time.Now().UTC().Add(-time.Second)
		if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
			t.Fatal(err)
		}
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		ready, err := svc.Get(ctx, model.ID)
		volume, valid := new(big.Rat).SetString(ready.Metrics.VolumeCM3)
		if err != nil || ready.Status != string(domain.Ready) || !valid || volume.Cmp(big.NewRat(1, 1)) != 0 || ready.Error != "" {
			t.Fatalf("restored storage did not parse the actual retained source: %+v %v", ready, err)
		}
		row := recoveryModelRow(t, ctx, model.ID)
		if row.ArchiveStoragePath != pending.ArchiveStoragePath || row.Sha256 != pending.Sha256 || row.AttemptCount != 2 {
			t.Fatalf("recovery replaced the original model: %+v", row)
		}
	})
}

// TestModelWorkerRuntimeFailuresRemainPending proves absence, startup errors and deadline termination retain retry qualification.
func TestModelWorkerRuntimeFailuresRemainPending(t *testing.T) {
	for _, scenario := range []string{"unconfigured", "missing-executable", "timeout", "worker-runtime-error"} {
		t.Run(scenario, func(t *testing.T) {
			config := Config{ParseTimeout: 100 * time.Millisecond}
			switch scenario {
			case "missing-executable":
				config.WorkerCommand = []string{filepath.Join(t.TempDir(), "missing-occt-worker")}
			case "timeout", "worker-runtime-error":
				config.WorkerCommand = []string{os.Args[0], "-test.run=^TestModelWorkerFailureProcess$", "--", scenario}
			}
			withRecoveryModel(t, "cube.step", []byte("ISO-10303-21; runtime failure fixture"), config, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
				if err := svc.Process(ctx, model.ID); !bizerr.Is(err, domain.CodeUnavailable) {
					t.Fatalf("runtime failure classified as invalid source: %+v", err)
				}
				row := recoveryModelRow(t, ctx, model.ID)
				if row.ParseStatus != string(domain.ReviewPending) || row.NextActionAt == nil || !row.NextActionAt.After(time.Now()) || row.ParseError == "" {
					t.Fatalf("worker failure did not schedule retry: %+v", row)
				}
			})
		})
	}
}

// TestModelWorkerFailureProcess is a subprocess-only runtime fixture; it never supplies a geometry volume or successful model.
func TestModelWorkerFailureProcess(t *testing.T) {
	scenario := ""
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) {
			scenario = os.Args[i+1]
			break
		}
	}
	switch scenario {
	case "timeout":
		<-time.After(time.Minute)
	case "worker-runtime-error":
		os.Exit(3)
	}

}

// TestInvalidMeshDoesNotRetry keeps malformed source terminal so infrastructure recovery cannot create a permanent invalid-input queue.
func TestInvalidMeshDoesNotRetry(t *testing.T) {
	withRecoveryModel(t, "open.obj", []byte("v 0 0 0\nv 10 0 0\nv 0 10 0\nf 1 2 3\n"), Config{}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		row := recoveryModelRow(t, ctx, model.ID)
		if row.ParseStatus != string(domain.Failed) || row.ParseError == "" || row.ParsedAt == nil {
			t.Fatalf("invalid mesh was not terminal: %+v", row)
		}
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		if repeated := recoveryModelRow(t, ctx, model.ID); repeated.AttemptCount != 1 || repeated.Version != row.Version {
			t.Fatalf("invalid geometry was retried: %+v", repeated)
		}
	})
}
