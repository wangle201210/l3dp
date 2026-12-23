// This file proves preview ownership, immutable source streaming and bounded concurrent admission without native rendering or cache IO.

package modeling

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/modeling/internal/geometry"
)

// makePreviewReady supplies real archived cube bytes with their stable measured result; preview does not invoke or substitute quotation geometry.
func makePreviewReady(t *testing.T, ctx context.Context, id int64) {
	t.Helper()
	metrics, err := json.Marshal(Metrics{VolumeCM3: "1", DimensionsMM: [3]string{"10", "10", "10"}, Unit: "mm", UnitAssumed: true, Watertight: true, Triangles: 12})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).Data(do.Model{ParseStatus: domain.Ready, BaseMetrics: string(metrics)}).Update(); err != nil {
		t.Fatal(err)
	}
}

// readPreview drains and closes one preview body, failing the test on stream errors.
func readPreview(t *testing.T, preview *Preview) []byte {
	t.Helper()
	data, err := io.ReadAll(preview.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := preview.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return data
}

// TestModelPreviewRevalidation covers stale and malformed validators as well as a matching private copy.
func TestModelPreviewRevalidation(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		makePreviewReady(t, ctx, model.ID)
		row := recoveryModelRow(t, ctx, model.ID)
		etag := strconv.Quote(row.Sha256)
		for _, headers := range [][]string{nil, {"*"}, {row.Sha256}, {"W/" + etag}, {etag, etag}, {strconv.Quote(strings.Repeat("0", 64))}} {
			file, err := svc.OpenPreview(ctx, model.ID, false, headers...)
			if err != nil {
				t.Fatal(err)
			}
			if file.NotModified || file.ETag != etag || file.Body == nil || !bytes.Equal(readPreview(t, file), []byte(cubeSTL)) {
				t.Fatalf("invalid or stale validator unexpectedly matched: %q", headers)
			}
		}
		reads := storage.reads
		file, err := svc.OpenPreview(ctx, model.ID, false, etag)
		if err != nil || !file.NotModified || file.ETag != etag || file.Format != "stl" || file.Body != nil || storage.reads != reads || svc.(*serviceImpl).previewGate.total != 0 {
			t.Fatalf("matched preview leaked a stream or lost the validator: %+v err=%v", file, err)
		}
	})
}

// TestModelPreviewOwnershipAndLifetime streams the original bytes and admits several concurrent viewers while bounding each viewer.
func TestModelPreviewOwnershipAndLifetime(t *testing.T) {
	withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		service := svc.(*serviceImpl)
		service.access = platformModelAccess{Service: service.access}
		makePreviewReady(t, ctx, model.ID)
		before := recoveryModelRow(t, ctx, model.ID)
		first, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		second, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatalf("one viewer could not open a second concurrent preview: %v", err)
		}
		if _, err := svc.OpenPreview(ctx, model.ID, false); !bizerr.Is(err, domain.CodePreviewBusy) {
			t.Fatalf("one viewer exceeded the per-viewer stream share: %v", err)
		}
		// Other viewers are unaffected by one customer's open streams.
		admin := platformModelContext(ctx, "l3dp:customers:read")
		platform, err := svc.OpenPreview(admin, model.ID, true)
		if err != nil {
			t.Fatalf("another viewer was blocked by one customer's streams: %v", err)
		}
		if service.previewGate.total != 3 {
			t.Fatalf("stream admission count is wrong: %d", service.previewGate.total)
		}
		for _, preview := range []*Preview{first, second, platform} {
			data := readPreview(t, preview)
			if !bytes.Equal(data, []byte(cubeSTL)) || preview.Format != "stl" || preview.ContentType != "model/stl" || preview.SizeBytes != int64(len(data)) {
				t.Fatalf("preview did not stream the original STL: %+v", preview)
			}
		}
		if err := first.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if service.previewGate.total != 0 || len(service.parsePermit) != 0 || storage.reads < 3 {
			t.Fatal("preview admission leaked or the original was not streamed")
		}
		if again, err := svc.OpenPreview(ctx, model.ID, false); err != nil {
			t.Fatalf("released admission was not reusable: %v", err)
		} else {
			readPreview(t, again)
		}
		if !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
			t.Fatal("read-only preview changed geometry, counters, timestamps or archive references")
		}
		if _, err := svc.OpenPreview(platformModelContext(ctx, "l3dp:orders:review"), model.ID, true); !bizerr.Is(err, domain.CodeDenied) {
			t.Fatalf("platform preview lacked customer visibility: %v", err)
		}
		current := bizctxcap.CurrentFromContext(ctx)
		now := time.Now().UTC()
		otherID := current.UserID + 1
		if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(otherID), RegisteredAt: &now}).Insert(); err != nil {
			t.Fatal(err)
		}
		other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: otherID})
		if _, err := svc.OpenPreview(other, model.ID, false, first.ETag); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatalf("another registered customer read private preview bytes: %v", err)
		}
		newUser := current.UserID + 2
		unregistered := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: newUser})
		if _, err := svc.OpenPreview(unregistered, model.ID, false, first.ETag); !bizerr.Is(err, domain.CodeRegistrationRequired) {
			t.Fatalf("unregistered user entered model preview: %v", err)
		}
		count, err := dao.Customer.Ctx(ctx).Where(do.Customer{HostUserId: strconv.Itoa(newUser)}).Count()
		if err != nil || count != 0 {
			t.Fatalf("preview GET created a customer profile: count=%d err=%v", count, err)
		}
		if service.previewGate.total != 0 {
			t.Fatal("refused previews leaked stream admission")
		}
	})
}

// TestPreviewGateBudgets checks the node-wide stream ceiling and idempotent release independently of storage.
func TestPreviewGateBudgets(t *testing.T) {
	gate := newPreviewGate()
	releases := make([]func(), 0, maxPreviewStreams)
	for i := range maxPreviewStreams {
		release, ok := gate.acquire("viewer-" + strconv.Itoa(i))
		if !ok {
			t.Fatalf("stream %d was refused below the node ceiling", i)
		}
		releases = append(releases, release)
	}
	if _, ok := gate.acquire("late-viewer"); ok {
		t.Fatal("node-wide stream ceiling was exceeded")
	}
	releases[0]()
	releases[0]()
	if gate.total != maxPreviewStreams-1 {
		t.Fatalf("release was not idempotent: %d", gate.total)
	}
	if _, ok := gate.acquire("late-viewer"); !ok {
		t.Fatal("released capacity was not reusable")
	}
}

// largePreviewSource supplies a lazily generated archive without allocating a 100 MiB fixture.
type largePreviewSource struct {
	storagecap.Service
	read int64
}

func (s *largePreviewSource) Read(p []byte) (int, error) {
	clear(p)
	s.read += int64(len(p))
	return len(p), nil
}

func (s *largePreviewSource) Get(context.Context, storagecap.GetInput) (*storagecap.GetOutput, error) {
	return &storagecap.GetOutput{Found: true, Body: io.NopCloser(io.LimitReader(s, MaxUploadBytes))}, nil
}

// TestLargePreviewStreaming checks both inclusive boundaries and avoids reading the source before delivery.
func TestLargePreviewStreaming(t *testing.T) {
	for _, tc := range []struct {
		extension string
		size      int64
		faces     int
		platform  bool
	}{
		{"stl", 84 + 50*2_000_000, 2_000_000, false},
		{"step", 100 * 1024 * 1024, 2_000_001, true},
		{"stp", 100 * 1024 * 1024, 2_000_001, false},
	} {
		t.Run(tc.extension, func(t *testing.T) {
			withRecoveryModel(t, "large."+tc.extension, []byte(cubeSTL), Config{}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				source := &largePreviewSource{}
				storage.Service = source
				if tc.platform {
					service.access = platformModelAccess{Service: service.access}
					ctx = platformModelContext(ctx, "l3dp:customers:read")
				}
				encoded, err := json.Marshal(Metrics{Triangles: tc.faces})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{ParseStatus: domain.Ready, SizeBytes: tc.size, BaseMetrics: string(encoded)}).Update(); err != nil {
					t.Fatal(err)
				}
				preview, err := svc.OpenPreview(ctx, model.ID, tc.platform)
				if err != nil {
					t.Fatal(err)
				}
				if source.read != 0 || preview.SizeBytes != tc.size || preview.Format != tc.extension {
					t.Fatalf("unexpected preview or eager read: %+v, read=%d", preview, source.read)
				}
				n, readErr := io.Copy(io.Discard, preview.Body)
				closeErr := preview.Body.Close()
				if readErr != nil || closeErr != nil || n != tc.size || source.read != tc.size || service.previewGate.total != 0 {
					t.Fatalf("incorrect streaming or release: delivered=%d read=%d streams=%d err=%v close=%v", n, source.read, service.previewGate.total, readErr, closeErr)
				}
			})
		})
	}
}

// TestModelPreviewRefusesNonReadyAndBudgets verifies metadata gates precede source reads and never affect quotation eligibility.
func TestModelPreviewRefusesNonReadyAndBudgets(t *testing.T) {
	for _, scenario := range []string{"pending", "processing", "failed", "source-size", "triangles", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				makePreviewReady(t, ctx, model.ID)
				expected := domain.CodeConflict
				var update do.Model
				switch scenario {
				case "pending", "processing", "failed":
					update.ParseStatus = domain.Status(scenario)
				case "source-size":
					update.SizeBytes = 100*1024*1024 + 1
					expected = domain.CodePreviewTooLarge
				case "triangles":
					encoded, err := json.Marshal(Metrics{Triangles: 2_000_001})
					if err != nil {
						t.Fatal(err)
					}
					update.BaseMetrics = string(encoded)
					expected = domain.CodePreviewTooLarge
				case "missing":
					storage.Service = &testStorage{data: make(map[string][]byte)}
					expected = domain.CodeUnavailable
				}
				if scenario != "missing" {
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(update).Update(); err != nil {
						t.Fatal(err)
					}
				}
				before := recoveryModelRow(t, ctx, model.ID)
				tag := strconv.Quote(before.Sha256)
				if scenario == "missing" {
					tag = ""
				}
				if _, err := svc.OpenPreview(ctx, model.ID, false, tag); !bizerr.Is(err, expected) {
					t.Fatalf("preview boundary %s not enforced: %v", scenario, err)
				}
				if service.previewGate.total != 0 || !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
					t.Fatal("failed preview changed parsing state or leaked admission")
				}
			})
		})
	}
}

// sourceOnlyPreviewStorage observes every storage operation after registration so display reads cannot silently use derived objects.
type sourceOnlyPreviewStorage struct {
	storagecap.Service
	reads  []string
	writes int
}

func (s *sourceOnlyPreviewStorage) Get(ctx context.Context, input storagecap.GetInput) (*storagecap.GetOutput, error) {
	s.reads = append(s.reads, input.Path)
	return s.Service.Get(ctx, input)
}

func (s *sourceOnlyPreviewStorage) Put(context.Context, storagecap.PutInput) (*storagecap.PutOutput, error) {
	s.writes++
	return nil, domain.Unavailable(nil)
}

// TestCADPreviewStreamsOriginalSource keeps STEP/STP bytes and units intact and needs neither native capacity nor derived storage.
func TestCADPreviewStreamsOriginalSource(t *testing.T) {
	original, err := os.ReadFile(filepath.Join("internal", "geometry", "testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"step", "stp"} {
		for _, unit := range []string{"MILLI", "CENTI"} {
			t.Run(format+"-"+unit, func(t *testing.T) {
				source := bytes.ReplaceAll(original, []byte("SI_UNIT(.MILLI.,.METRE.)"), []byte("SI_UNIT(."+unit+".,.METRE.)"))
				if unit == "CENTI" && bytes.Equal(source, original) {
					t.Fatal("centimeter fixture was not changed")
				}
				withRecoveryModel(t, "cube."+format, source, Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
					service := svc.(*serviceImpl)
					service.parseGeometry = func(context.Context, geometry.Format, []byte, geometry.Config) (geometry.Metrics, error) {
						t.Error("browser preview invoked server-side quotation geometry")
						return geometry.Metrics{}, domain.Unavailable(nil)
					}
					makePreviewReady(t, ctx, model.ID)
					// The quotation mesh count does not describe the browser's own CAD display tessellation.
					encoded, err := json.Marshal(Metrics{Triangles: maxPreviewTriangles + 1})
					if err != nil {
						t.Fatal(err)
					}
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{BaseMetrics: string(encoded)}).Update(); err != nil {
						t.Fatal(err)
					}
					before := recoveryModelRow(t, ctx, model.ID)
					archive := storage.Service.(*testStorage)
					puts := archive.puts
					archived := bytes.Clone(archive.data[before.ArchiveStoragePath])
					observed := &sourceOnlyPreviewStorage{Service: storage}
					service.storage = observed
					service.parsePermit <- struct{}{}
					defer func() { <-service.parsePermit }()
					preview, err := svc.OpenPreview(ctx, model.ID, false)
					if err != nil {
						t.Fatal(err)
					}
					received := readPreview(t, preview)
					if !bytes.Equal(received, source) || preview.Format != format || preview.ContentType != "model/step" || preview.SizeBytes != int64(len(source)) || preview.Filename != "model-"+strconv.FormatInt(model.ID, 10)+"."+format {
						t.Fatalf("CAD original bytes, units or metadata changed: %+v", preview)
					}
					if !reflect.DeepEqual(observed.reads, []string{before.ArchiveStoragePath}) || observed.writes != 0 || archive.puts != puts || !bytes.Equal(archive.data[before.ArchiveStoragePath], archived) {
						t.Fatal("read-only CAD preview accessed derived storage or changed original bytes")
					}
					if len(service.parsePermit) != 1 || service.previewGate.total != 0 || !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
						t.Fatal("CAD preview used the native permit, changed parsing state or leaked stream admission")
					}
				})
			})
		}
	}
}
