// This file verifies the active three-format boundary across upload, direct registration, legacy model reads, quotation, preview and parsing.

package modeling

import (
	"bytes"
	"context"
	"testing"
	"time"

	"lina-core/pkg/bizerr"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
)

// TestRetiredFormatsRejectAcrossModelBoundaries keeps old stored metadata from silently re-enabling removed runtime formats.
func TestRetiredFormatsRejectAcrossModelBoundaries(t *testing.T) {
	for _, extension := range []string{"obj", "3mf"} {
		t.Run(extension, func(t *testing.T) {
			withQuotaModels(t, []int64{1024}, func(t *testing.T, ctx context.Context, svc Service, inputs []QuoteItemInput) {
				id := inputs[0].ModelID
				if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: id}).Data(do.Model{Extension: extension}).Update(); err != nil {
					t.Fatal(err)
				}
				impl := svc.(*serviceImpl)
				impl.files = recoveryModelFiles{filename: "retired." + extension, data: []byte(cubeSTL)}
				if _, err := svc.Upload(ctx, "retired."+extension, bytes.NewBufferString(cubeSTL), int64(len(cubeSTL))); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("removed format upload reached the file center: %v", err)
				}
				if _, err := svc.Register(ctx, "retired-file-reference"); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("direct registration accepted a removed format: %v", err)
				}
				if page, err := svc.List(ctx, 1, 20); err != nil || page.Total != 0 || len(page.Items) != 0 {
					t.Fatalf("removed model remained selectable: %+v %v", page, err)
				}
				if _, err := svc.Get(ctx, id); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatalf("removed model remained directly readable: %v", err)
				}
				if _, err := svc.Quote(ctx, inputs, false, ""); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("historical ready model enabled removed format quotation: %v", err)
				}
				if _, err := svc.OpenPreview(ctx, id, false); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("historical ready model enabled removed format preview: %v", err)
				}
				if err := svc.Process(ctx, id); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("direct parse accepted a removed format: %v", err)
				}
				impl.access = platformModelAccess{Service: impl.access}
				row := recoveryModelRow(t, ctx, id)
				admin := platformModelContext(ctx, "l3dp:customers:read", "l3dp:orders:review")
				if page, err := svc.ListForCustomer(admin, row.CustomerId, 1, 20); err != nil || page.Total != 0 {
					t.Fatalf("platform still offered a removed model: %+v %v", page, err)
				}
				if err := svc.Reparse(admin, id, row.Version); !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("manual reparse accepted a removed model: %v", err)
				}
				if after := recoveryModelRow(t, ctx, id); after.Version != row.Version || after.ParseStatus != row.ParseStatus || after.Extension != extension {
					t.Fatal("retired format boundary modified stored history")
				}
			})
		})
	}
}

// TestRegistrationCannotReturnReadyRetiredFormat prevents same-content uploads renamed to an allowed extension from returning an unsupported ready archive.
// Failed old records may still follow the existing explicit format-correction path before their final projection is checked.
func TestRegistrationCannotReturnReadyRetiredFormat(t *testing.T) {
	for _, extension := range []string{"obj", "3mf"} {
		for _, status := range []domain.Status{domain.Ready, domain.Failed} {
			t.Run(extension+"/"+string(status), func(t *testing.T) {
				withRecoveryModel(t, "cube.stl", []byte(cubeSTL), Config{ParseTimeout: time.Second}, func(t *testing.T, ctx context.Context, svc Service, _ *recoveryModelStorage, model Model) {
					if _, err := dao.Model.Ctx(ctx).Where(do.Model{Id: model.ID}).Data(do.Model{Extension: extension, ParseStatus: status}).Update(); err != nil {
						t.Fatal(err)
					}
					before := recoveryModelRow(t, ctx, model.ID)
					svc.(*serviceImpl).files = recoveryModelFiles{filename: "allowed.stl", data: []byte(cubeSTL)}
					out, err := svc.Register(ctx, "allowed-extension-same-content")
					current := recoveryModelRow(t, ctx, model.ID)
					if status == domain.Ready {
						if !bizerr.Is(err, domain.CodeInvalid) || out.ID != 0 || current.Version != before.Version || current.Extension != extension || current.SourceFileId != before.SourceFileId {
							t.Fatalf("same hash returned or replaced a retired ready format: out=%+v row=%+v err=%v", out, current, err)
						}
					} else if err != nil || out.ID != model.ID || out.Extension != "stl" || out.Status != string(domain.ReviewPending) || current.Version != before.Version+1 || current.ArchiveStoragePath != before.ArchiveStoragePath || current.Sha256 != before.Sha256 {
						t.Fatalf("explicit correction of a failed source was blocked or changed its content: out=%+v row=%+v err=%v", out, current, err)
					}
				})
			})
		}
	}
}
