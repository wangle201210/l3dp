// This file verifies immediate parsing, detached task context and bounded recovery against an isolated test database and the linked SDK.
// Each fixture owns its committed customer/models and drains background work before deleting rows or restoring database configuration.

package modeling

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/gtrace"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// dispatchRequestKey represents request-owned state that must not survive task submission.
type dispatchRequestKey struct{}

// dispatchObservation captures only context facts, without retaining an HTTP or transaction context.
type dispatchObservation struct {
	at           time.Time
	requestValue any
	traceID      string
	canceled     error
	transaction  bool
	userID       int
}

// dispatchStorage observes real archive reads and can hold one parse before its SDK invocation.
type dispatchStorage struct {
	*testStorage
	hold   <-chan struct{}
	reads  atomic.Int32
	active atomic.Int32
	peak   atomic.Int32
	seen   chan dispatchObservation
}

// Get ignores registration's missing-object probe and observes only reads of archived source bytes.
func (s *dispatchStorage) Get(ctx context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	out, err := s.testStorage.Get(ctx, in)
	if err != nil || out == nil || !out.Found {
		return out, err
	}
	s.reads.Add(1)
	active := s.active.Add(1)
	defer s.active.Add(-1)
	for old := s.peak.Load(); active > old; old = s.peak.Load() {
		if s.peak.CompareAndSwap(old, active) {
			break
		}
	}
	s.seen <- dispatchObservation{
		at:           time.Now(),
		requestValue: ctx.Value(dispatchRequestKey{}), traceID: gtrace.GetTraceID(ctx), canceled: ctx.Err(),
		transaction: gdb.TXFromCtx(ctx, dao.Model.DB().GetGroup()) != nil,
		userID:      bizctxcap.CurrentFromContext(ctx).UserID,
	}
	if s.hold != nil {
		select {
		case <-s.hold:
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), out.Body.Close())
		}
	}
	return out, nil
}

// TestModelFileFailuresRetryWithinSeconds observes real persisted attempts without a cron tick or manually changing due times.
func TestModelFileFailuresRetryWithinSeconds(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	fixture.service.parseGeometry = expiredSourceParse
	model, err := fixture.service.Register(fixture.ctx, fixture.files[0])
	if err != nil {
		t.Fatal(err)
	}
	var previous time.Time
	for attempt := 1; attempt <= 3; attempt++ {
		var seen dispatchObservation
		select {
		case seen = <-fixture.storage.seen:
		case <-time.After(10 * time.Second):
			t.Fatalf("attempt %d still waits for minute recovery", attempt)
		}
		if attempt > 1 {
			minimum := 2 * time.Second
			if attempt == 3 {
				minimum = 5 * time.Second
			}
			if elapsed := seen.at.Sub(previous); elapsed < minimum {
				t.Fatalf("retry fired before its durable backoff: attempt=%d elapsed=%v minimum=%v", attempt, elapsed, minimum)
			}
		}
		previous = seen.at
	}
	waitDispatchIdle(t, fixture.service)
	row := recoveryModelRow(t, fixture.ctx, model.ID)
	if row.ParseStatus != string(domain.Failed) || row.SourceFailureCount != 3 || row.AttemptCount != 3 || fixture.storage.reads.Load() != 3 {
		t.Fatalf("file retry limit or original record lost: %+v", row)
	}
}

// TestModelSDKSoftDeadlineRetainsPermit prevents a timed-out native calculation from admitting concurrent work before it returns.
func TestModelSDKSoftDeadlineRetainsPermit(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{ParseTimeout: 30 * time.Millisecond}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
		var (
			service  = svc.(*serviceImpl)
			entered  = make(chan context.Context, 1)
			release  = make(chan struct{})
			finished = make(chan struct{})
			result   = make(chan error, 1)
		)
		unblock := sync.OnceFunc(func() { close(release) })
		service.parseGeometry = func(parseCtx context.Context, format geometry.Format, data []byte, config geometry.Config) (geometry.Metrics, error) {
			entered <- parseCtx
			<-release
			return geometry.Parse(parseCtx, format, data, config)
		}
		go func() {
			defer close(finished)
			result <- service.Process(ctx, model.ID)
		}()
		t.Cleanup(func() {
			unblock()
			<-finished
		})
		var parseCtx context.Context
		select {
		case parseCtx = <-entered:
		case <-time.After(time.Second):
			t.Fatal("model did not enter its synchronous SDK calculation")
		}
		select {
		case <-parseCtx.Done():
		case <-time.After(time.Second):
			t.Fatal("SDK soft deadline was not carried into the calculation")
		}
		select {
		case <-finished:
			t.Fatal("Process abandoned a still-running native calculation")
		default:
		}
		if len(service.parsePermit) != 1 {
			t.Fatal("soft timeout released the shared parser permit early")
		}
		waitingCtx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
		defer cancel()
		if err := service.Process(waitingCtx, model.ID); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("another parsing entry bypassed the occupied permit: %v", err)
		}
		unblock()
		select {
		case err := <-result:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("completed calculation lost its elapsed deadline: %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("SDK return did not release Process")
		}
		<-finished
		row := recoveryModelRow(t, ctx, model.ID)
		if len(service.parsePermit) != 0 || row.ParseStatus != string(domain.ReviewPending) || row.AttemptCount != 1 || row.SourceFailureCount != 1 || row.ParsedAt != nil {
			t.Fatalf("soft deadline published metrics, claimed twice or leaked capacity: %+v", row)
		}
	})
}

// TestRecoveryAfterNativeDeadline covers both deadline orders without relying on a slow real model.
func TestRecoveryAfterNativeDeadline(t *testing.T) {
	for _, fileFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "file-first", false: "job-first"}[fileFirst], func(t *testing.T) {
			f := newDispatchFixture(t, nil)
			requireDispatchRecoveryScope(t, f)
			// Simulate a saturated immediate queue. Only the recovery worker should claim this model.
			for range cap(f.service.parseAdmission) {
				f.service.parseAdmission <- struct{}{}
			}
			t.Cleanup(func() {
				for range cap(f.service.parseAdmission) {
					<-f.service.parseAdmission
				}
			})
			model, err := f.service.Register(f.ctx, f.files[0])
			if err != nil {
				t.Fatal(err)
			}
			if fileFirst {
				f.service.config.ParseTimeout = 100 * time.Millisecond
			}
			for attempt := 1; attempt <= 3; attempt++ {
				// Skip the durable wait only in this isolated test.
				due := time.Now().UTC().Add(-time.Second)
				if _, err := dao.Model.Ctx(f.ctx).Where(do.Model{Id: model.ID}).Data(do.Model{NextActionAt: &due}).Update(); err != nil {
					t.Fatal(err)
				}
				job, cancel := context.WithTimeout(f.ctx, 3*time.Second)
				f.service.parseGeometry = func(parseCtx context.Context, format geometry.Format, data []byte, config geometry.Config) (geometry.Metrics, error) {
					if fileFirst {
						<-parseCtx.Done()
					}
					cancel()
					return geometry.Parse(parseCtx, format, data, config)
				}
				err := f.service.ProcessPending(job, 1)
				cancel()
				row := recoveryModelRow(t, f.ctx, model.ID)
				wantStatus, wantFailures := domain.ReviewPending, 0
				if fileFirst {
					wantFailures = attempt
					if attempt == 3 {
						wantStatus = domain.Failed
					}
				}
				if row.AttemptCount != attempt || row.SourceFailureCount != wantFailures || row.ParseStatus != string(wantStatus) {
					t.Fatalf("unexpected recovery state after attempt %d: %+v (err=%v)", attempt, row, err)
				}
			}
		})
	}
}

// TestDelayedParserClosedPoolReleasesAdmission proves a delayed submission cannot leak capacity after shutdown.
func TestDelayedParserClosedPoolReleasesAdmission(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	fixture.service.parsePool.Close()
	fixture.service.enqueueParseAt(fixture.ctx, 0, time.Now().Add(20*time.Millisecond))
	if len(fixture.service.parseAdmission) != 1 {
		t.Fatal("delayed work was not included in the shared admission budget")
	}
	waitDispatchIdle(t, fixture.service)
	if fixture.storage.reads.Load() != 0 {
		t.Fatal("closed pool invoked storage")
	}
}

// dispatchFiles provides two immutable, distinct sources without changing dependencies while a worker runs.
type dispatchFiles struct {
	filecap.Service
	sources map[filecap.FileID][]byte
}

// OpenMine supplies the same official owned-file boundary used by ordinary registration.
func (s dispatchFiles) OpenMine(_ context.Context, id filecap.FileID) (*filecap.FileContent, error) {
	body, ok := s.sources[id]
	if !ok {
		return nil, domain.NotFound()
	}
	return &filecap.FileContent{Filename: "cube.stl", Reader: io.NopCloser(bytes.NewReader(body)), SizeBytes: int64(len(body))}, nil
}

// dispatchFixture owns a fresh actor, source references and service for exactly one test.
type dispatchFixture struct {
	ctx        context.Context
	service    *serviceImpl
	storage    *dispatchStorage
	customerID int64
	files      [2]string
}

// newDispatchFixture refuses the demonstration database before any write and restores the original global group after draining its workers.
func newDispatchFixture(t *testing.T, hold <-chan struct{}) *dispatchFixture {
	t.Helper()
	var (
		original = slices.Clone(gdb.GetConfig("default"))
		link     = cmp.Or(os.Getenv("L3DP_TEST_DATABASE"), "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable")
		fixture  = &dispatchFixture{}
	)
	if err := gdb.SetConfigGroup("default", gdb.ConfigGroup{{Link: link}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// t.Context is already canceled during cleanup; keep cleanup confined to this database until all background admissions are released.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 15*time.Second)
		defer cancel()
		if fixture.service != nil {
			waitDispatchIdle(t, fixture.service)
			fixture.service.parsePool.Close()
		}
		if fixture.customerID != 0 {
			if _, err := dao.Model.Ctx(ctx).Where(do.Model{CustomerId: fixture.customerID}).Delete(); err != nil {
				t.Error(err)
			}
			if _, err := dao.Customer.Ctx(ctx).Where(do.Customer{Id: fixture.customerID}).Delete(); err != nil {
				t.Error(err)
			}
		}
		if err := gdb.SetConfigGroup("default", original); err != nil {
			t.Error(err)
		}
	})
	database, err := dao.Model.DB().GetValue(t.Context(), "SELECT current_database()")
	if err != nil {
		t.Fatal(err)
	}
	if name := database.String(); name != "l3dp_test" && !strings.HasPrefix(name, "l3dp_test_") {
		t.Fatalf("immediate parsing tests require l3dp_test or l3dp_test_*; refusing database %q", name)
	}
	key, err := domain.Number("M")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.ParseInt(key[len(key)-7:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	var (
		userID = 1_000_000_000 + int(uid)
		now    = time.Now().UTC()
	)
	fixture.ctx = bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: userID, DataScope: 4})
	fixture.customerID, err = dao.Customer.Ctx(fixture.ctx).Data(do.Customer{HostUserId: strconv.Itoa(userID), RegisteredAt: &now}).InsertAndGetId()
	if err != nil {
		t.Fatal(err)
	}
	fixture.files = [2]string{key + "-first", key + "-second"}
	actor, err := access.New(testBiz{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	fixture.storage = &dispatchStorage{testStorage: &testStorage{data: make(map[string][]byte)}, hold: hold, seen: make(chan dispatchObservation, 32)}
	files := dispatchFiles{sources: map[filecap.FileID][]byte{
		filecap.FileID(fixture.files[0]): []byte(cubeSTL),
		filecap.FileID(fixture.files[1]): []byte(cubeSTL + "\n"),
	}}
	service, err := New(actor, files, fixture.storage, testPricing{}, Config{ParseTimeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	fixture.service = service.(*serviceImpl)
	return fixture
}

// waitDispatchIdle ensures no admitted task or direct recovery invocation can outlive row cleanup or a database switch.
func waitDispatchIdle(t *testing.T, service *serviceImpl) {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for len(service.parseAdmission) != 0 || len(service.parsePermit) != 0 || service.parsePool.Size() != 0 {
		select {
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("parser did not release its admissions and permit before fixture cleanup")
		}
	}
}

// waitDispatchReady observes a committed business result rather than merely pool submission.
func waitDispatchReady(t *testing.T, fixture *dispatchFixture, id int64) *entity.Model {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		row := recoveryModelRow(t, fixture.ctx, id)
		if row.ParseStatus == string(domain.Ready) {
			return row
		}
		if row.ParseStatus == string(domain.Failed) || row.ParseError != "" {
			t.Fatalf("immediate source parsing failed: %+v", row)
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatalf("model %d did not become ready without a scheduler tick: %+v", id, row)
		}
	}
}

// requireDispatchRecoveryScope prevents the recovery scan from modifying another fixture's due records in a reused test database.
func requireDispatchRecoveryScope(t *testing.T, fixture *dispatchFixture) {
	t.Helper()
	count, err := dao.Model.Ctx(fixture.ctx).WhereNot(dao.Model.Columns().CustomerId, fixture.customerID).
		WhereIn(dao.Model.Columns().ParseStatus, []domain.Status{domain.ReviewPending, domain.Processing}).
		WhereLTE(dao.Model.Columns().NextActionAt, time.Now().UTC()).Count()
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("recovery test requires an isolated test database without other due models")
	}
}

// TestModelDispatchImmediate proves standalone registration reaches real SDK metrics without invoking Process or cron.
func TestModelDispatchImmediate(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	registered, err := fixture.service.Register(fixture.ctx, fixture.files[0])
	if err != nil {
		t.Fatal(err)
	}
	row := waitDispatchReady(t, fixture, registered.ID)
	model, err := modelProjection(row)
	if err != nil || model.Metrics.VolumeCM3 != "1" || row.AttemptCount != 1 || fixture.storage.reads.Load() != 1 {
		t.Fatalf("standalone registration did not parse exactly once: %+v reads=%d err=%v", model, fixture.storage.reads.Load(), err)
	}
}

// TestModelDispatchContextDetached proves a canceled request cannot cancel the task or retain request, identity or transaction values.
func TestModelDispatchContextDetached(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	fixture.service.parsePermit <- struct{}{}
	release := sync.OnceFunc(func() { <-fixture.service.parsePermit })
	t.Cleanup(release)
	ctx, cancel := context.WithCancel(context.WithValue(fixture.ctx, dispatchRequestKey{}, "private request state"))
	t.Cleanup(cancel)
	const traceID = "0123456789abcdef0123456789abcdef"
	ctx, err := gtrace.WithTraceID(ctx, traceID)
	if err != nil {
		t.Fatal(err)
	}
	registered, err := fixture.service.Register(ctx, fixture.files[0])
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	release()
	waitDispatchReady(t, fixture, registered.ID)
	observed := <-fixture.storage.seen
	if observed.requestValue != nil || observed.canceled != nil || observed.transaction || observed.userID != 0 || observed.traceID != traceID {
		t.Fatalf("task retained request state or lost tracing: %+v", observed)
	}
}

// TestModelDispatchSerializesRecovery proves duplicate immediate submissions and a competing recovery scan calculate each source once, with one parser at a time.
func TestModelDispatchSerializesRecovery(t *testing.T) {
	hold := make(chan struct{})
	fixture := newDispatchFixture(t, hold)
	release := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	var models [2]Model
	err := dao.Model.Transaction(fixture.ctx, func(ctx context.Context, _ gdb.TX) error {
		for i := range models {
			model, err := fixture.service.Register(ctx, fixture.files[i])
			if err != nil {
				return err
			}
			models[i] = model
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.service.enqueueParse(fixture.ctx, models[0].ID)
	select {
	case <-fixture.storage.seen:
	case <-time.After(5 * time.Second):
		t.Fatal("immediate parser did not claim its source")
	}
	fixture.service.enqueueParse(fixture.ctx, models[0].ID)
	requireDispatchRecoveryScope(t, fixture)
	recoveryDone := make(chan error, 1)
	recoveryFinished := make(chan struct{})
	go func() {
		defer close(recoveryFinished)
		recoveryDone <- fixture.service.ProcessPending(fixture.ctx, 2)
	}()
	t.Cleanup(func() {
		release()
		<-recoveryFinished
	})
	// The first source is held inside parsing; recovery must wait before claiming the second source.
	select {
	case err := <-recoveryDone:
		t.Fatalf("recovery bypassed the active parser: %v", err)
	case <-fixture.storage.seen:
		t.Fatal("recovery performed a concurrent source calculation")
	case <-time.After(100 * time.Millisecond):
	}
	if row := recoveryModelRow(t, fixture.ctx, models[1].ID); row.ParseStatus != string(domain.ReviewPending) || row.AttemptCount != 0 {
		t.Fatalf("recovery claimed before acquiring the shared permit: %+v", row)
	}
	release()
	select {
	case err := <-recoveryDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("recovery did not finish after the immediate parser released its permit")
	}
	for _, model := range models {
		if row := waitDispatchReady(t, fixture, model.ID); row.AttemptCount != 1 {
			t.Fatalf("competing workers calculated a model more than once: %+v", row)
		}
	}
	waitDispatchIdle(t, fixture.service)
	if reads, peak := fixture.storage.reads.Load(), fixture.storage.peak.Load(); reads != 2 || peak != 1 {
		t.Fatalf("unexpected source calculations or concurrency: reads=%d peak=%d", reads, peak)
	}
}

// TestModelDispatchAdmissionFallback proves saturation and a closed pool preserve a successful registration for normal recovery.
func TestModelDispatchAdmissionFallback(t *testing.T) {
	for _, scenario := range []string{"saturated", "closed"} {
		t.Run(scenario, func(t *testing.T) {
			fixture := newDispatchFixture(t, nil)
			var release func()
			if scenario == "saturated" {
				for range cap(fixture.service.parseAdmission) {
					fixture.service.parseAdmission <- struct{}{}
				}
				release = sync.OnceFunc(func() {
					for range cap(fixture.service.parseAdmission) {
						<-fixture.service.parseAdmission
					}
				})
				t.Cleanup(release)
			} else {
				fixture.service.parsePool.Close()
			}
			registered, err := fixture.service.Register(fixture.ctx, fixture.files[0])
			if err != nil {
				t.Fatalf("submission failure reversed committed registration: %v", err)
			}
			if row := recoveryModelRow(t, fixture.ctx, registered.ID); row.ParseStatus != string(domain.ReviewPending) || row.AttemptCount != 0 || fixture.storage.reads.Load() != 0 {
				t.Fatalf("unadmitted source was claimed or lost recovery eligibility: %+v", row)
			}
			if release != nil {
				release()
			}
			if len(fixture.service.parseAdmission) != 0 {
				t.Fatal("failed pool submission leaked admission capacity")
			}
			requireDispatchRecoveryScope(t, fixture)
			if err := fixture.service.ProcessPending(fixture.ctx, 1); err != nil {
				t.Fatal(err)
			}
			if row := waitDispatchReady(t, fixture, registered.ID); row.AttemptCount != 1 || fixture.storage.reads.Load() != 1 {
				t.Fatalf("fallback did not calculate the persisted source once: %+v", row)
			}
		})
	}
}

// TestModelDispatchTransactionDeferred proves caller-owned transactions neither submit tasks nor leave writes after rollback.
func TestModelDispatchTransactionDeferred(t *testing.T) {
	fixture := newDispatchFixture(t, nil)
	rollback := gerror.New("rollback immediate dispatcher fixture")
	err := dao.Model.Transaction(fixture.ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("uncommitted registration", func(t *testing.T) {
			model, err := fixture.service.Register(ctx, fixture.files[0])
			if err != nil {
				t.Fatal(err)
			}
			row := recoveryModelRow(t, ctx, model.ID)
			if row.ParseStatus != string(domain.ReviewPending) || row.AttemptCount != 0 || len(fixture.service.parseAdmission) != 0 || fixture.service.parsePool.Jobs() != 0 || fixture.storage.reads.Load() != 0 {
				t.Fatalf("uncommitted registration escaped into background work: %+v", row)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	count, err := dao.Model.Ctx(fixture.ctx).Where(do.Model{CustomerId: fixture.customerID}).Count()
	if err != nil || count != 0 || len(fixture.service.parseAdmission) != 0 {
		t.Fatalf("rolled-back model or background admission survived: count=%d err=%v", count, err)
	}
}
