// This file proves preview ownership, immutable parsing state, bounded decompression and admission lifetime without changing stored sources.

package modeling

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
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

// TestModelPreviewOwnershipAndLifetime compares real returned bytes and holds the single preview slot until Body.Close.
func TestModelPreviewOwnershipAndLifetime(t *testing.T) {
	withRecoveryModel(t, "cube.obj", []byte(cubeOBJ), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, storage *recoveryModelStorage, model Model) {
		service := svc.(*serviceImpl)
		service.access = platformModelAccess{Service: service.access}
		makePreviewReady(t, ctx, model.ID)
		before := recoveryModelRow(t, ctx, model.ID)
		preview, err := svc.OpenPreview(ctx, model.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(preview.Body)
		if err != nil || !bytes.Equal(data, []byte(cubeOBJ)) || preview.Format != "obj" || preview.ContentType != "model/obj" || preview.SizeBytes != int64(len(data)) {
			t.Fatalf("preview did not return the verified original OBJ: %+v err=%v", preview, err)
		}
		if _, err := svc.OpenPreview(ctx, model.ID, false); !bizerr.Is(err, domain.CodePreviewBusy) {
			t.Fatalf("second preview bypassed a still-open body: %v", err)
		}
		if err := preview.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if err := preview.Body.Close(); err != nil {
			t.Fatal(err)
		}
		admin := platformModelContext(ctx, "l3dp:customers:read")
		preview, err = svc.OpenPreview(admin, model.ID, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := preview.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
			t.Fatal("read-only preview changed geometry, counters, timestamps or archive references")
		}
		if len(service.previewPermit) != 0 || len(service.parsePermit) != 0 || storage.reads < 2 {
			t.Fatal("preview admission leaked or the original was not read")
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
	})
}

// TestModelPreviewRefusesNonReadyAndBudgets verifies metadata gates precede source reads and never affect quotation eligibility.
func TestModelPreviewRefusesNonReadyAndBudgets(t *testing.T) {
	for _, scenario := range []string{"pending", "processing", "failed", "source-size", "triangles", "digest", "missing", "native-busy"} {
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
				case "digest":
					update.Sha256 = "wrong-digest"
				case "missing":
					storage.Service = &testStorage{data: make(map[string][]byte)}
					expected = domain.CodeUnavailable
				case "native-busy":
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
				if len(service.previewPermit) != 0 || !reflect.DeepEqual(before, recoveryModelRow(t, ctx, model.ID)) {
					t.Fatal("failed preview changed parsing state or leaked admission")
				}
			})
		})
	}
}

// TestPreviewZipBudgets verifies actual decompression, entry count and malformed archive refusal without copying the SDK's 3MF decoder.
func TestPreviewZipBudgets(t *testing.T) {
	for _, scenario := range []string{"ordinary", "too-many", "decompressed", "malformed"} {
		t.Run(scenario, func(t *testing.T) {
			var compressed bytes.Buffer
			writer := zip.NewWriter(&compressed)
			entries := 1
			if scenario == "too-many" {
				entries = maxPreviewZipEntries + 1
			}
			for i := range entries {
				entry, err := writer.Create(strconv.Itoa(i) + ".model")
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "decompressed" {
					block := make([]byte, 1024*1024)
					for range maxPreviewZipBytes/len(block) + 1 {
						if _, err := entry.Write(block); err != nil {
							t.Fatal(err)
						}
					}
				} else if _, err := entry.Write([]byte("actual bounded source entry")); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			data := compressed.Bytes()
			if scenario == "malformed" {
				data = data[:20]
			}
			err := validatePreviewZip(data)
			if scenario == "ordinary" && err != nil {
				t.Fatal(err)
			}
			if (scenario == "decompressed" || scenario == "too-many") && !bizerr.Is(err, domain.CodePreviewTooLarge) {
				t.Fatalf("zip resource limit was not enforced: %v", err)
			}
			if scenario == "malformed" && !bizerr.Is(err, domain.CodeInvalid) {
				t.Fatalf("malformed archive accepted: %v", err)
			}
		})
	}
}
