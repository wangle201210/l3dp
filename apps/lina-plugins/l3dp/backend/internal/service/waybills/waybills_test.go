// This file verifies private PDF idempotency, interrupted writes, shared locking and permission-scoped downloads using isolated owner fakes.
// No test reads deployment configuration, calls an external provider or changes a database.

package waybills_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/lockcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/integration"
	"lina-plugin-l3dp/backend/internal/service/logistics"
	"lina-plugin-l3dp/backend/internal/service/ordering"
	"lina-plugin-l3dp/backend/internal/service/waybills"
	"lina-plugin-l3dp/backend/internal/testutil/waybillpdf"
)

// shipmentAuthority models the existing callback match and platform read contracts without replacing their production policies.
type shipmentAuthority struct {
	logistics.Service
	id           int64
	resolveErr   error
	readErr      error
	resolveCalls int
	readCalls    int
	lastOrder    int64
	lastView     ordering.View
	lastWaybill  string
}

func (s *shipmentAuthority) ResolveWaybill(_ context.Context, number string) (int64, error) {
	s.resolveCalls++
	s.lastWaybill = number
	return s.id, s.resolveErr
}

func (s *shipmentAuthority) Get(_ context.Context, orderID int64, view ordering.View) (logistics.Detail, error) {
	s.readCalls++
	s.lastOrder, s.lastView = orderID, view
	return logistics.Detail{Shipment: logistics.Shipment{ID: s.id}}, s.readErr
}

// privateStorage can leave the same incomplete object that a non-atomic provider write exposes after failure.
type privateStorage struct {
	storagecap.Service
	mu       sync.Mutex
	objects  map[string][]byte
	puts     []storagecap.PutInput
	gets     int
	closes   int
	lists    []storagecap.ListCursorInput
	pages    map[string]*storagecap.ListCursorOutput
	getErr   error
	putMode  string
	readErr  error
	closeErr error
	listErr  error
	started  chan struct{}
	resume   chan struct{}
}

// storedBody records closure and can expose read/close failures without leaving a live backend stream.
type storedBody struct {
	io.Reader
	owner    *privateStorage
	readErr  error
	closeErr error
}

func (b *storedBody) Read(p []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}
	return b.Reader.Read(p)
}

func (b *storedBody) Close() error {
	b.owner.mu.Lock()
	defer b.owner.mu.Unlock()
	b.owner.closes++
	return b.closeErr
}

func (s *privateStorage) Get(ctx context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.getErr != nil {
		return nil, s.getErr
	}
	data, found := s.objects[in.Path]
	if !found {
		return &storagecap.GetOutput{}, nil
	}
	return &storagecap.GetOutput{Found: true, Body: &storedBody{Reader: bytes.NewReader(bytes.Clone(data)), owner: s, readErr: s.readErr, closeErr: s.closeErr}}, nil
}

func (s *privateStorage) Put(ctx context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.puts = append(s.puts, storagecap.PutInput{Path: in.Path, Size: in.Size, ContentType: in.ContentType, Overwrite: in.Overwrite})
	started, resume := s.started, s.resume
	s.mu.Unlock()
	if started != nil {
		close(started)
		select {
		case <-resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, found := s.objects[in.Path]; found && !in.Overwrite {
		return nil, errors.New("object already exists")
	}
	switch s.putMode {
	case "before":
		return nil, errors.New("write failed before creating an object")
	case "partial":
		s.objects[in.Path] = bytes.Clone(data[:len(data)/2])
		return nil, errors.New("write failed after creating a partial object")
	case "truncated-success":
		s.objects[in.Path] = bytes.Clone(data[:len(data)/2])
		return &storagecap.PutOutput{}, nil
	case "complete-error":
		s.objects[in.Path] = bytes.Clone(data)
		return nil, errors.New("write completed but its result was lost")
	default:
		s.objects[in.Path] = bytes.Clone(data)
		return &storagecap.PutOutput{}, nil
	}
}

func (s *privateStorage) ListCursor(_ context.Context, in storagecap.ListCursorInput) (*storagecap.ListCursorOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists = append(s.lists, in)
	if s.listErr != nil {
		return nil, s.listErr
	}
	if s.pages != nil {
		return s.pages[in.Cursor], nil
	}
	keys := make([]string, 0, len(s.objects))
	for key := range s.objects {
		if strings.HasPrefix(key, in.Prefix) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	var (
		updated = time.UnixMilli(1796266500123)
		result  = &storagecap.ListCursorOutput{}
	)
	for _, key := range keys[:min(len(keys), in.Limit)] {
		result.Objects = append(result.Objects, &storagecap.Object{Path: key, Size: int64(len(s.objects[key])), UpdatedAt: &updated, Visibility: storagecap.VisibilityPrivate})
	}
	return result, nil
}

// sharedLock scopes tickets by document and records whether cancellation-safe release retained its request context.
type sharedLock struct {
	lockcap.Service
	mu                sync.Mutex
	held              map[string]string
	acquires          []lockcap.AcquireInput
	releases          []lockcap.ReleaseInput
	acquireErr        error
	releaseErr        error
	releaseContextErr error
	releaseRemaining  time.Duration
	releaseScope      any
}

type scopeKey struct{}

func (s *sharedLock) Acquire(ctx context.Context, in lockcap.AcquireInput) (*lockcap.AcquireOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.acquires = append(s.acquires, in)
	if s.acquireErr != nil {
		return nil, s.acquireErr
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 10*time.Second || in.Lease != 30*time.Second || len(in.Name) != len("sf-wb:")+32 {
		return nil, errors.New("missing bounded lock operation or invalid lease/name")
	}
	if s.held[in.Name] != "" {
		return &lockcap.AcquireOutput{}, nil
	}
	ticket := "ticket-" + strconv.Itoa(len(s.acquires))
	s.held[in.Name] = ticket
	return &lockcap.AcquireOutput{Acquired: true, Ticket: ticket}, nil
}

func (s *sharedLock) Release(ctx context.Context, in lockcap.ReleaseInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releases = append(s.releases, in)
	s.releaseContextErr = ctx.Err()
	s.releaseScope = ctx.Value(scopeKey{})
	if deadline, ok := ctx.Deadline(); ok {
		s.releaseRemaining = time.Until(deadline)
	}
	if s.held[in.Name] != in.Ticket {
		return errors.New("wrong lock ticket")
	}
	delete(s.held, in.Name)
	return s.releaseErr
}

// fixture constructs fresh owner state for each test; no test depends on a previous callback or storage residue.
func fixture(t *testing.T) (waybills.Service, *shipmentAuthority, *privateStorage, *sharedLock) {
	t.Helper()
	var (
		shipments = &shipmentAuthority{id: 17}
		storage   = &privateStorage{objects: make(map[string][]byte)}
		lock      = &sharedLock{held: make(map[string]string)}
	)
	svc, err := waybills.New(shipments, storage, lock)
	if err != nil {
		t.Fatal(err)
	}
	return svc, shipments, storage, lock
}

// document uses inert complete PDF bytes; the protocol parser has separate signature and Base64 tests.
func document() integration.WaybillDocument {
	return integration.WaybillDocument{WaybillNo: "SF100000000001", FileName: "opaque-carrier-file.pdf", TemplateCode: "template-1", SeqNo: 1, AreaNo: 1, PageNo: 1, Content: waybillpdf.Fixture(0)}
}

// requireCode distinguishes a business denial from a test setup or unexpected provider failure.
func requireCode(t *testing.T, err error, code *bizerr.Code) {
	t.Helper()
	if !bizerr.Is(err, code) {
		t.Fatalf("expected %s, got %+v", code.RuntimeCode(), err)
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %+v", err)
	}
}

// TestNewRejectsMissingOwners checks construction errors without creating substitute runtime services.
func TestNewRejectsMissingOwners(t *testing.T) {
	_, shipments, storage, lock := fixture(t)
	for _, missing := range []int{0, 1, 2} {
		var err error
		switch missing {
		case 0:
			_, err = waybills.New(nil, storage, lock)
		case 1:
			_, err = waybills.New(shipments, nil, lock)
		case 2:
			_, err = waybills.New(shipments, storage, nil)
		}
		if err == nil {
			t.Fatal("missing runtime owner accepted")
		}
	}
}

// TestReceiveReplayConflictAndDownload checks immutable identity/content, safe projections and a detached complete download snapshot.
func TestReceiveReplayConflictAndDownload(t *testing.T) {
	svc, shipments, storage, lock := fixture(t)
	in := document()
	requireOK(t, svc.Receive(t.Context(), in))
	requireOK(t, svc.Receive(t.Context(), in))
	changed := in
	changed.Content = waybillpdf.Fixture(700)
	requireCode(t, svc.Receive(t.Context(), changed), domain.CodeConflict)
	page, err := svc.List(t.Context(), 91, "", 20)
	requireOK(t, err)
	if len(page.Items) != 1 || len(storage.puts) != 1 || shipments.lastWaybill != in.WaybillNo || shipments.lastOrder != 91 || shipments.lastView != ordering.Platform {
		t.Fatal("callback replay, shipment identity or platform read scope changed")
	}
	file := page.Items[0]
	if len(file.ID) != 64 || file.Filename != "waybill-17-"+file.ID[:8]+".pdf" || file.SizeBytes != int64(len(in.Content)) || file.UpdatedAt != 1796266500123 || strings.Contains(storage.puts[0].Path, in.FileName) || storage.puts[0].Overwrite || storage.puts[0].ContentType != "application/pdf" {
		t.Fatalf("unsafe document projection or original callback path escaped: %+v", file)
	}
	download, err := svc.Open(t.Context(), 91, file.ID)
	requireOK(t, err)
	storage.objects[storage.puts[0].Path] = []byte("changed after the download lock was released")
	content, err := io.ReadAll(download.Body)
	requireOK(t, err)
	requireOK(t, download.Body.Close())
	if !bytes.Equal(content, in.Content) || download.Filename != file.Filename || download.SizeBytes != file.SizeBytes || len(lock.held) != 0 || storage.gets != storage.closes+1 {
		t.Fatal("download was partial, mutable, leaked its lock or leaked an open storage body")
	}
}

// TestReceiveInterruptedWriteRecovery verifies repair of incomplete objects without ever overwriting a different complete PDF.
func TestReceiveInterruptedWriteRecovery(t *testing.T) {
	for _, mode := range []string{"before", "partial", "truncated-success", "complete-error"} {
		t.Run(mode, func(t *testing.T) {
			svc, _, storage, lock := fixture(t)
			storage.putMode = mode
			err := svc.Receive(t.Context(), document())
			if mode == "complete-error" {
				requireOK(t, err)
			} else {
				requireCode(t, err, domain.CodeUnavailable)
			}
			id := strings.TrimSuffix(path.Base(storage.puts[0].Path), ".pdf")
			if mode == "partial" || mode == "truncated-success" {
				_, err = svc.Open(t.Context(), 91, id)
				requireCode(t, err, domain.CodeUnavailable)
			}
			storage.putMode = ""
			requireOK(t, svc.Receive(t.Context(), document()))
			download, err := svc.Open(t.Context(), 91, id)
			requireOK(t, err)
			data, err := io.ReadAll(download.Body)
			requireOK(t, err)
			requireOK(t, download.Body.Close())
			if !bytes.Equal(data, document().Content) || len(lock.held) != 0 {
				t.Fatal("retry did not recover the exact complete PDF or release its lock")
			}
			if mode == "partial" || mode == "truncated-success" {
				if len(storage.puts) != 2 || !storage.puts[1].Overwrite {
					t.Fatal("incomplete provider object could not be repaired under the shared lock")
				}
			} else if mode == "complete-error" && len(storage.puts) != 1 {
				t.Fatal("verified complete write was unnecessarily repeated")
			}
		})
	}
}

// TestConcurrentReceiveAndOpenUseTheSameHostLock proves independent service instances cannot read or overwrite a pending write.
func TestConcurrentReceiveAndOpenUseTheSameHostLock(t *testing.T) {
	var (
		svc, shipments, storage, lock = fixture(t)
		started                       = make(chan struct{})
		resume                        = make(chan struct{})
		finished                      = make(chan error, 1)
	)
	storage.started, storage.resume = started, resume
	other, err := waybills.New(shipments, storage, lock)
	requireOK(t, err)
	go func() { finished <- svc.Receive(t.Context(), document()) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("write did not reach the isolated backend")
	}
	storage.mu.Lock()
	id := strings.TrimSuffix(path.Base(storage.puts[0].Path), ".pdf")
	storage.mu.Unlock()
	requireCode(t, other.Receive(t.Context(), document()), domain.CodeUnavailable)
	_, err = other.Open(t.Context(), 91, id)
	requireCode(t, err, domain.CodeUnavailable)
	close(resume)
	requireOK(t, <-finished)
	if len(lock.releases) != 1 || len(lock.held) != 0 || len(storage.puts) != 1 {
		t.Fatal("busy contender released the writer's ticket or reached Put")
	}
}

// TestCancelledWriteStillReleases tests the independent one-second release context and propagation of provider/release failures.
func TestCancelledWriteStillReleases(t *testing.T) {
	var (
		svc, _, storage, lock = fixture(t)
		started               = make(chan struct{})
		finished              = make(chan error, 1)
	)
	storage.started, storage.resume = started, make(chan struct{})
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), scopeKey{}, "original-plugin-scope"))
	t.Cleanup(cancel)
	go func() { finished <- svc.Receive(ctx, document()) }()
	<-started
	cancel()
	requireCode(t, <-finished, domain.CodeUnavailable)
	if lock.releaseContextErr != nil || lock.releaseScope != "original-plugin-scope" || lock.releaseRemaining <= 0 || lock.releaseRemaining > time.Second || len(lock.held) != 0 {
		t.Fatal("cancelled callback lost its scoped, bounded lock release")
	}
}

// TestListIsBoundedAndUsesOnlyMetadata preserves opaque cursor state and filters every foreign or non-canonical path in one page.
func TestListIsBoundedAndUsesOnlyMetadata(t *testing.T) {
	svc, _, storage, _ := fixture(t)
	var (
		id     = strings.Repeat("a", 64)
		next   = strings.Repeat("b", 64)
		cursor = "opaque/from+caller=="
	)
	storage.pages = map[string]*storagecap.ListCursorOutput{
		cursor:          {Objects: []*storagecap.Object{{Path: "waybills/17/" + id + ".pdf", Size: 128}, nil, {Path: "waybills/18/" + id + ".pdf"}, {Path: "waybills/17/nested/" + id + ".pdf"}, {Path: "waybills/17/../../escape.pdf"}}, NextCursor: "opaque/next=="},
		"opaque/next==": {Objects: []*storagecap.Object{{Path: "waybills/17/" + next + ".pdf", Size: 256}}},
	}
	first, err := svc.List(t.Context(), 91, cursor, 999)
	requireOK(t, err)
	second, err := svc.List(t.Context(), 91, first.NextCursor, 0)
	requireOK(t, err)
	if len(first.Items) != 1 || first.Items[0].ID != id || first.Items[0].UpdatedAt != 0 || len(second.Items) != 1 || second.Items[0].ID != next || second.NextCursor != "" || len(storage.lists) != 2 || storage.gets != 0 {
		t.Fatal("cursor pagination performed content lookups, leaked foreign paths or changed continuation state")
	}
	if storage.lists[0].Prefix != "waybills/17/" || storage.lists[0].Cursor != cursor || storage.lists[0].Limit != 100 || storage.lists[1].Limit != 1 {
		t.Fatal("listing exceeded its fixed metadata budget or parsed the host cursor")
	}
}

// TestReadAuthorizationAndPathRejection proves permission failures short-circuit storage and every open ID stays inside one shipment.
func TestReadAuthorizationAndPathRejection(t *testing.T) {
	svc, shipments, storage, lock := fixture(t)
	shipments.readErr = domain.Denied()
	_, err := svc.List(t.Context(), 91, "", 20)
	requireCode(t, err, domain.CodeDenied)
	_, err = svc.Open(t.Context(), 91, strings.Repeat("a", 64))
	requireCode(t, err, domain.CodeDenied)
	if len(storage.lists) != 0 || storage.gets != 0 || len(lock.acquires) != 0 {
		t.Fatal("platform authorization denial still reached private storage")
	}
	shipments.readErr = nil
	for _, id := range []string{"", "../escape", strings.Repeat("A", 64), strings.Repeat("a", 64) + ".pdf", "/" + strings.Repeat("a", 63), strings.Repeat("a", 63) + "g"} {
		_, err = svc.Open(t.Context(), 91, id)
		requireCode(t, err, domain.CodeInvalid)
	}
	if storage.gets != 0 || len(lock.acquires) != 0 {
		t.Fatal("malformed document identity reached storage or lock namespaces")
	}
	shipments.id = 0
	page, err := svc.List(t.Context(), 91, "", 20)
	requireOK(t, err)
	if page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatal("order without a shipment returned a null or nonempty page")
	}
	_, err = svc.Open(t.Context(), 91, strings.Repeat("a", 64))
	requireCode(t, err, domain.CodeNotFound)
}

// TestReceiveInvalidAndUnresolvedDocuments rejects oversized/incomplete PDFs and absent or ambiguous waybill ownership before private I/O.
func TestReceiveInvalidAndUnresolvedDocuments(t *testing.T) {
	for _, body := range [][]byte{nil, []byte("not a PDF"), []byte("%PDF-1.7\nno trailer"), append([]byte("%PDF-"), bytes.Repeat([]byte("x"), integration.MaxWaybillBytes)...)} {
		svc, shipments, storage, lock := fixture(t)
		in := document()
		in.Content = body
		requireCode(t, svc.Receive(t.Context(), in), domain.CodeInvalid)
		if shipments.resolveCalls != 0 || storage.gets != 0 || len(lock.acquires) != 0 {
			t.Fatal("invalid PDF reached shipment resolution or persistence")
		}
	}
	for _, failure := range []error{domain.NotFound(), domain.Conflict()} {
		svc, shipments, storage, lock := fixture(t)
		shipments.resolveErr = failure
		if err := svc.Receive(t.Context(), document()); !errors.Is(err, failure) {
			t.Fatal("waybill matching failure was replaced or ignored")
		}
		if storage.gets != 0 || len(lock.acquires) != 0 {
			t.Fatal("unresolved or ambiguous waybill reached storage")
		}
	}
}

// TestInvalidPDFRetry keeps a bad push from reserving a key and permits repair of an old incomplete object.
func TestInvalidPDFRetry(t *testing.T) {
	svc, _, storage, _ := fixture(t)
	in := document()
	broken := []byte("%PDF-%%EOF")
	in.Content = broken
	requireCode(t, svc.Receive(t.Context(), in), domain.CodeInvalid)
	if len(storage.puts) != 0 {
		t.Fatal("invalid document was saved")
	}
	requireOK(t, svc.Receive(t.Context(), document()))
	key := storage.puts[0].Path
	storage.objects[key] = broken
	_, err := svc.Open(t.Context(), 91, strings.TrimSuffix(path.Base(key), ".pdf"))
	requireCode(t, err, domain.CodeUnavailable)
	requireOK(t, svc.Receive(t.Context(), document()))
	if !bytes.Equal(storage.objects[key], document().Content) {
		t.Fatal("incomplete stored PDF could not be repaired")
	}
}

// TestPDFLimitAndDocumentIdentity checks the inclusive byte budget and every authenticated metadata dimension of the stable document ID.
func TestPDFLimitAndDocumentIdentity(t *testing.T) {
	svc, _, storage, _ := fixture(t)
	in := document()
	in.Content = waybillpdf.Fixture(integration.MaxWaybillBytes)
	requireOK(t, svc.Receive(t.Context(), in))
	oversized := in
	oversized.Content = append(bytes.Clone(in.Content[:len(in.Content)-5]), []byte("x%%EOF")...)
	requireCode(t, svc.Receive(t.Context(), oversized), domain.CodeInvalid)
	for _, field := range []string{"filename", "template", "sequence", "area", "page"} {
		next := document()
		switch field {
		case "filename":
			next.FileName = "another-carrier-file.pdf"
		case "template":
			next.TemplateCode = "template-2"
		case "sequence":
			next.SeqNo = 2
		case "area":
			next.AreaNo = 2
		case "page":
			next.PageNo = 2
		}
		requireOK(t, svc.Receive(t.Context(), next))
	}
	if len(storage.objects) != 6 {
		t.Fatal("distinct authenticated document identities collided")
	}
}

// TestBackendAndReleaseErrorsStayVisible covers acquire, storage read/close and release failures, including simultaneous conflict/release errors.
func TestBackendAndReleaseErrorsStayVisible(t *testing.T) {
	for _, failure := range []string{"acquire", "get", "read", "close", "release", "conflict-release", "list", "oversized-read"} {
		t.Run(failure, func(t *testing.T) {
			svc, _, storage, lock := fixture(t)
			in := document()
			requireOK(t, svc.Receive(t.Context(), in))
			id := strings.TrimSuffix(path.Base(storage.puts[0].Path), ".pdf")
			sentinel := errors.New("test owner failure")
			switch failure {
			case "acquire":
				lock.acquireErr = sentinel
			case "get":
				storage.getErr = sentinel
			case "read":
				storage.readErr = sentinel
			case "close":
				storage.closeErr = sentinel
			case "release", "conflict-release":
				lock.releaseErr = sentinel
			case "list":
				storage.listErr = sentinel
			case "oversized-read":
				storage.objects[storage.puts[0].Path] = bytes.Repeat([]byte("x"), integration.MaxWaybillBytes+1)
			}
			var err error
			if failure == "list" {
				_, err = svc.List(t.Context(), 91, "", 20)
			} else if failure == "conflict-release" {
				in.Content = waybillpdf.Fixture(700)
				err = svc.Receive(t.Context(), in)
				requireCode(t, err, domain.CodeConflict)
				if !errors.Is(err, sentinel) {
					t.Fatal("the lock release failure was lost behind the document conflict")
				}
			} else {
				_, err = svc.Open(t.Context(), 91, id)
			}
			if failure != "conflict-release" {
				requireCode(t, err, domain.CodeUnavailable)
			}
			if len(lock.held) != 0 {
				t.Fatal("failed operation leaked a host lock")
			}
		})
	}
}
