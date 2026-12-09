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
	"strings"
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
	readError   bool
	missing     bool
	readFailure error
	reads       int
	observe     func(context.Context)
}

func (s *recoveryModelStorage) Get(ctx context.Context, input storagecap.GetInput) (*storagecap.GetOutput, error) {
	s.reads++
	if s.observe != nil {
		s.observe(ctx)
	}
	if s.readFailure != nil {
		return nil, s.readFailure
	}
	if s.missing {
		return &storagecap.GetOutput{Found: false}, nil
	}
	if s.readError {
		return nil, gerror.New("temporary test storage outage")
	}
	return s.Service.Get(ctx, input)
}

// TestModelRecoveryBatchDeadline verifies the batch budget and stops claiming more rows after cancellation.
func TestModelRecoveryBatchDeadline(t *testing.T) {
	for _, scenario := range []string{"batch-budget", "caller-cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{ParseTimeout: 10 * time.Minute}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				var (
					past   = time.Now().UTC().Add(-time.Minute)
					future = time.Now().UTC().Add(time.Hour)
				)
				// Isolate this batch in the rollback transaction without deleting preexisting records.
				if _, err := dao.Model.Ctx(ctx).WhereNot("id", model.ID).WhereIn("parse_status", []domain.Status{domain.ReviewPending, domain.Processing}).Data(do.Model{NextActionAt: &future}).Update(); err != nil {
					t.Fatal(err)
				}
				original := recoveryModelRow(t, ctx, model.ID)
				second, err := dao.Model.Ctx(ctx).Data(do.Model{CustomerId: original.CustomerId, SourceFileId: "batch-second", Sha256: strings.Repeat("a", 64), Extension: "stl", SizeBytes: original.SizeBytes, ArchiveStoragePath: original.ArchiveStoragePath + "-second", ArchivedAt: original.ArchivedAt, NextActionAt: &past}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
					t.Fatal(err)
				}
				batchCtx, cancel := context.WithCancel(ctx)
				defer cancel()
				storage.reads = 0
				storage.readError = true
				storage.observe = func(parseCtx context.Context) {
					deadline, ok := parseCtx.Deadline()
					if !ok || time.Until(deadline) > recoveryBatchTimeout {
						t.Errorf("model batch lost its execution deadline: %v %t", deadline, ok)
					}
					if scenario == "caller-cancelled" {
						cancel()
					}
				}
				if err := svc.ProcessPending(batchCtx, 2); err == nil {
					t.Fatal("recovery swallowed storage failure or cancellation")
				}
				if scenario == "caller-cancelled" {
					if row := recoveryModelRow(t, ctx, second); row.AttemptCount != 0 || storage.reads != 1 {
						t.Fatalf("cancelled batch claimed another source: %+v reads=%d", row, storage.reads)
					}
				} else if storage.reads != 2 {
					t.Fatalf("bounded batch did not visit both due sources: %d", storage.reads)
				}
			})
		})
	}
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
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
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
		if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{SourceFailureCount: maxParseAttempts - 1}).Update(); err != nil {
			t.Fatal(err)
		}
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
	case "signal":
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		if err := process.Kill(); err != nil {
			t.Fatal(err)
		}
	case "worker-runtime-error":
		os.Exit(3)
	case "malformed-output":
		if _, err := os.Stdout.WriteString("invalid worker output"); err != nil {
			os.Exit(3)
		}
	}

}

// TestModelPlatformOutagesKeepRetrying proves infrastructure failures do not consume the source-specific failure budget.
func TestModelPlatformOutagesKeepRetrying(t *testing.T) {
	for _, scenario := range []string{"storage", "missing-source", "storage-timeout", "empty-archive", "archive-mismatch", "missing-executable", "worker-runtime-error"} {
		t.Run(scenario, func(t *testing.T) {
			config := Config{ParseTimeout: time.Second}
			if scenario == "missing-executable" {
				config.WorkerCommand = []string{filepath.Join(t.TempDir(), "missing-worker")}
			} else if scenario == "worker-runtime-error" {
				config.WorkerCommand = []string{os.Args[0], "-test.run=^TestModelWorkerFailureProcess$", "--", scenario}
			}
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), config, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				storage.readError = scenario == "storage"
				storage.missing = scenario == "missing-source"
				if scenario == "storage-timeout" {
					storage.readFailure = context.DeadlineExceeded
				}
				if scenario == "archive-mismatch" || scenario == "empty-archive" {
					row := recoveryModelRow(t, ctx, model.ID)
					data := []byte(cubeSTL + "\n")
					if scenario == "empty-archive" {
						data = nil
					}
					storage.Service.(*testStorage).data[row.ArchiveStoragePath] = data
				}
				for attempt := 1; attempt <= 5; attempt++ {
					past := time.Now().UTC().Add(-time.Second)
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
						t.Fatal(err)
					}
					before := time.Now()
					if err := svc.Process(ctx, model.ID); !bizerr.Is(err, domain.CodeUnavailable) {
						t.Fatalf("platform error lost its retry: %v", err)
					}
					row := recoveryModelRow(t, ctx, model.ID)
					if row.SourceFailureCount != 0 || row.AttemptCount != attempt || row.ParseStatus != string(domain.ReviewPending) || row.ParsedAt != nil || row.NextActionAt.Before(before.Add(time.Duration(attempt)*time.Minute)) {
						t.Fatalf("platform outage consumed file budget or lost backoff: %+v", row)
					}
				}
			})
		})
	}
}

// TestModelAutomaticRetryBudget proves file execution failures become terminal after exactly three failures.
func TestModelAutomaticRetryBudget(t *testing.T) {
	for _, scenario := range []string{"timeout", "signal", "malformed-output"} {
		t.Run(scenario, func(t *testing.T) {
			config := Config{ParseTimeout: 100 * time.Millisecond}
			config.WorkerCommand = []string{os.Args[0], "-test.run=^TestModelWorkerFailureProcess$", "--", scenario}
			withRecoveryModel(t, "cube.step", []byte("ISO-10303-21; retry budget fixture"), config, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				storage.reads = 0
				for attempt := 1; attempt <= maxParseAttempts; attempt++ {
					past := time.Now().UTC().Add(-time.Second)
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
						t.Fatal(err)
					}
					err := svc.Process(ctx, model.ID)
					row := recoveryModelRow(t, ctx, model.ID)
					if row.AttemptCount != attempt || row.SourceFailureCount != attempt || row.ArchiveStoragePath == "" || row.Sha256 == "" {
						t.Fatalf("attempt or immutable source lost: %+v", row)
					}
					if attempt < maxParseAttempts {
						if !bizerr.Is(err, domain.CodeUnavailable) || row.ParseStatus != string(domain.ReviewPending) || row.ParsedAt != nil {
							t.Fatalf("recoverable attempt not deferred: %+v err=%v", row, err)
						}
					} else if err != nil || row.ParseStatus != string(domain.Failed) || row.ParseError != exhaustedParseDescription || row.ParsedAt == nil {
						t.Fatalf("retry budget did not stop runtime work: %+v err=%v", row, err)
					}
				}
				terminal := recoveryModelRow(t, ctx, model.ID)
				if err := svc.Process(ctx, model.ID); err != nil {
					t.Fatal(err)
				}
				if row := recoveryModelRow(t, ctx, model.ID); row.Version != terminal.Version || row.AttemptCount != maxParseAttempts || storage.reads != maxParseAttempts {
					t.Fatalf("terminal model was processed again: %+v reads=%d", row, storage.reads)
				}
			})
		})
	}
}

// TestModelFinalAttemptCanRecover ensures the retry cap does not reject a successful third parse.
func TestModelFinalAttemptCanRecover(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		storage.readError = true
		for range maxParseAttempts - 1 {
			past := time.Now().UTC().Add(-time.Second)
			if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
				t.Fatal(err)
			}
			if err := svc.Process(ctx, model.ID); !bizerr.Is(err, domain.CodeUnavailable) {
				t.Fatalf("temporary storage failure lost its retry: %v", err)
			}
		}
		storage.readError = false
		if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{SourceFailureCount: maxParseAttempts - 1}).Update(); err != nil {
			t.Fatal(err)
		}
		past := time.Now().UTC().Add(-time.Second)
		if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &past}).Update(); err != nil {
			t.Fatal(err)
		}
		if err := svc.Process(ctx, model.ID); err != nil {
			t.Fatal(err)
		}
		row := recoveryModelRow(t, ctx, model.ID)
		if row.ParseStatus != string(domain.Ready) || row.AttemptCount != maxParseAttempts || row.ParseError != "" || row.ParsedAt == nil {
			t.Fatalf("final successful parse became terminal failure: %+v", row)
		}
	})
}

// TestModelExhaustedStaleClaimsStopWithoutIO covers process death and preexisting unbounded-retry records.
func TestModelExhaustedStaleClaimsStopWithoutIO(t *testing.T) {
	for _, attempts := range []int{maxParseAttempts, maxParseAttempts + 10} {
		t.Run(strconv.Itoa(attempts), func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				past := time.Now().UTC().Add(-time.Second)
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{ParseStatus: domain.Processing, AttemptCount: attempts, SourceFailureCount: maxParseAttempts, NextActionAt: &past}).Update(); err != nil {
					t.Fatal(err)
				}
				storage.reads = 0
				if err := svc.Process(ctx, model.ID); err != nil {
					t.Fatal(err)
				}
				row := recoveryModelRow(t, ctx, model.ID)
				if row.ParseStatus != string(domain.Failed) || row.AttemptCount != attempts || row.ParseError != exhaustedParseDescription || row.ParsedAt == nil || storage.reads != 0 {
					t.Fatalf("stale final attempt invoked I/O or remained retryable: %+v reads=%d", row, storage.reads)
				}
			})
		})
	}
}

// TestInvalidMeshDoesNotRetry keeps malformed source terminal so infrastructure recovery cannot create a permanent invalid-input queue.
func TestInvalidMeshDoesNotRetry(t *testing.T) {
	withRecoveryModel(t, "open.stl", []byte("solid open\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 10 0 0\nvertex 0 10 0\nendloop\nendfacet\nendsolid open\n"), Config{}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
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
