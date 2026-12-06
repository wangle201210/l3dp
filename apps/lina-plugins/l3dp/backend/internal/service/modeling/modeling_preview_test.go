// This file proves preview ownership, read-only streaming, concurrent admission and one-time CAD display mesh caching.

package modeling

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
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

// previewMesh builds a finite binary STL whose header proves the source digest, matching the trusted worker contract.
func previewMesh(t *testing.T, digest string, triangles int) []byte {
	t.Helper()
	data := make([]byte, 84+50*triangles)
	copy(data, "L3DP_PREVIEW_V1 "+digest)
	binary.LittleEndian.PutUint32(data[80:84], uint32(triangles))
	for triangle := range triangles {
		for coordinate := range 12 {
			offset := 84 + 50*triangle + 4*coordinate
			binary.LittleEndian.PutUint32(data[offset:offset+4], math.Float32bits(float32(coordinate)))
		}
	}
	return data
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

// TestModelPreviewOwnershipAndLifetime streams the original bytes and admits several concurrent viewers while bounding each viewer.
func TestModelPreviewOwnershipAndLifetime(t *testing.T) {
	withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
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
			if !bytes.Equal(data, []byte(cubeOBJ)) || preview.Format != "obj" || preview.ContentType != "model/obj" || preview.SizeBytes != int64(len(data)) {
				t.Fatalf("preview did not stream the original OBJ: %+v", preview)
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
		if _, err := svc.OpenPreview(other, model.ID, false); !bizerr.Is(err, domain.CodeNotFound) {
			t.Fatalf("another registered customer read private preview bytes: %v", err)
		}
		newUser := current.UserID + 2
		unregistered := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: newUser})
		if _, err := svc.OpenPreview(unregistered, model.ID, false); !bizerr.Is(err, domain.CodeRegistrationRequired) {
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

// TestModelPreviewRefusesNonReadyAndBudgets verifies metadata gates precede source reads and never affect quotation eligibility.
func TestModelPreviewRefusesNonReadyAndBudgets(t *testing.T) {
	for _, scenario := range []string{"pending", "processing", "failed", "source-size", "triangles", "missing", "native-busy"} {
		t.Run(scenario, func(t *testing.T) {
			withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				makePreviewReady(t, ctx, model.ID)
				expected := domain.CodeConflict
				var update do.Model
				switch scenario {
				case "pending", "processing", "failed":
					update.ParseStatus = domain.Status(scenario)
				case "source-size":
					update.SizeBytes = maxPreviewSourceBytes + 1
					expected = domain.CodePreviewTooLarge
				case "triangles":
					encoded, err := json.Marshal(Metrics{Triangles: maxPreviewTriangles + 1})
					if err != nil {
						t.Fatal(err)
					}
					update.BaseMetrics = string(encoded)
					expected = domain.CodePreviewTooLarge
				case "missing":
					storage.Service = &testStorage{data: make(map[string][]byte)}
					expected = domain.CodeUnavailable
				case "native-busy":
					// Without a cached display mesh, CAD generation needs the shared native permit and fails fast.
					update.Extension = "step"
					service.parsePermit <- struct{}{}
					defer func() { <-service.parsePermit }()
					expected = domain.CodePreviewBusy
				}
				if scenario != "missing" {
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(update).Update(); err != nil {
						t.Fatal(err)
					}
				}
				before := recoveryModelRow(t, ctx, model.ID)
				if _, err := svc.OpenPreview(ctx, model.ID, false); !bizerr.Is(err, expected) {
					t.Fatalf("preview boundary %s not enforced: %v", scenario, err)
				}
				if service.previewGate.total != 0 || !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
					t.Fatal("failed preview changed parsing state or leaked admission")
				}
			})
		})
	}
}

// TestCADPreviewStreamsCachedMesh proves cached display meshes need no native work, ignore the pricing mesh count,
// reject a wrong-source cache and return a stable refusal once generation was refused.
func TestCADPreviewStreamsCachedMesh(t *testing.T) {
	for _, scenario := range []string{"cached", "wrong-source", "refused"} {
		t.Run(scenario, func(t *testing.T) {
			withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second, WorkerCommand: []string{filepath.Join(t.TempDir(), "missing-worker")}}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
				service := svc.(*serviceImpl)
				makePreviewReady(t, ctx, model.ID)
				// A dense pricing mesh must not block a CAD display mesh that has its own triangle budget.
				encoded, err := json.Marshal(Metrics{Triangles: maxPreviewTriangles + 1})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{Extension: "step", BaseMetrics: string(encoded)}).Update(); err != nil {
					t.Fatal(err)
				}
				row := recoveryModelRow(t, ctx, model.ID)
				archive := storage.Service.(*testStorage)
				mesh := previewMesh(t, row.Sha256, 2)
				switch scenario {
				case "cached":
					archive.data[cadPreviewPath(row, cadPreviewObject)] = mesh
				case "wrong-source":
					archive.data[cadPreviewPath(row, cadPreviewObject)] = previewMesh(t, "0000000000000000000000000000000000000000000000000000000000000000", 2)
				case "refused":
					archive.data[cadPreviewPath(row, cadPreviewRefusal)] = []byte("refused")
				}
				preview, err := svc.OpenPreview(ctx, model.ID, false)
				switch scenario {
				case "cached":
					if err != nil {
						t.Fatal(err)
					}
					data := readPreview(t, preview)
					if !bytes.Equal(data, mesh) || preview.Format != "stl" || preview.SizeBytes != int64(len(mesh)) {
						t.Fatalf("cached CAD mesh was not streamed intact: %+v", preview)
					}
				case "wrong-source":
					if !bizerr.Is(err, domain.CodeUnavailable) {
						t.Fatalf("a mesh for another source was served: %v", err)
					}
				case "refused":
					if !bizerr.Is(err, domain.CodePreviewTooLarge) {
						t.Fatalf("cached refusal did not short-circuit native work: %v", err)
					}
				}
				if service.previewGate.total != 0 || len(service.parsePermit) != 0 {
					t.Fatal("CAD preview leaked admission or the native permit")
				}
			})
		})
	}
}

// TestCADPreviewGeneratedOnce runs the real trusted worker once, then streams the cached mesh without native execution.
func TestCADPreviewGeneratedOnce(t *testing.T) {
	worker := os.Getenv("L3DP_PREVIEW_WORKER")
	if worker == "" {
		t.Skip("set L3DP_PREVIEW_WORKER to a freshly built trusted preview worker")
	}
	source, err := os.ReadFile(filepath.Join("internal", "geometry", "testdata", "cube.step"))
	if err != nil {
		t.Fatal(err)
	}
	withRecoveryModel(t, "cube.step", source, Config{ParseTimeout: time.Minute, WorkerCommand: []string{worker}}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		service := svc.(*serviceImpl)
		makePreviewReady(t, ctx, model.ID)
		row := recoveryModelRow(t, ctx, model.ID)
		generated, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		first := readPreview(t, generated)
		archive := storage.Service.(*testStorage)
		if cached := archive.data[cadPreviewPath(row, cadPreviewObject)]; !bytes.Equal(cached, first) {
			t.Fatal("generated CAD mesh was not cached beside the archive")
		}
		service.config.WorkerCommand = []string{filepath.Join(t.TempDir(), "missing-worker")}
		cached, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatalf("second viewer needed native work again: %v", err)
		}
		if !bytes.Equal(readPreview(t, cached), first) {
			t.Fatal("cached CAD preview differs from the generated mesh")
		}
	})
}
