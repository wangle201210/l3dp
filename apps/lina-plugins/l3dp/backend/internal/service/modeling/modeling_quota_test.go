// This file proves the 100 MiB single-source and 500 MiB order quotas using tiny real-DB metadata fixtures, without allocating large uploads.
// Quote totals come from owned persisted model sizes and are independent of repeated selections or print quantity.

package modeling

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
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
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// withQuotaModels stores only size snapshots and one-centimeter metrics; the fixture creates no corresponding large storage object.
func withQuotaModels(t *testing.T, sizes []int64, run func(*testing.T, context.Context, Service, []QuoteItemInput)) {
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
	svc, err := New(actor, testFileService{}, &testStorage{data: make(map[string][]byte)}, testPricing{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	key, err := domain.Number("Q")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.ParseInt(key[len(key)-7:], 16, 32)
	if err != nil {
		t.Fatal(err)
	}
	user := 1000000000 + int(uid)
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: user, DataScope: 4})
	rollback := gerror.New("rollback model source quota fixture")
	err = dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		t.Run("rollback-only", func(t *testing.T) {
			now := time.Now().UTC()
			customer, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: strconv.Itoa(user), RegisteredAt: &now}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			material, err := dao.Material.Ctx(ctx).Data(do.Material{Code: key, Name: "quota material", DensityGCm3: "1", PricePerGramFen: "1", PricingParams: `{}`}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			inputs := make([]QuoteItemInput, 0, len(sizes))
			for i, size := range sizes {
				id, err := dao.Model.Ctx(ctx).Data(do.Model{CustomerId: customer, SourceFileId: key + strconv.Itoa(i), SizeBytes: size, Sha256: strings.Repeat(strconv.Itoa(i+1), 64), Extension: "stl", ArchiveStoragePath: "quota/" + key + "/" + strconv.Itoa(i), ArchivedAt: &now, ParseStatus: domain.Ready, BaseMetrics: `{"volumeCm3":"1","dimensionsMm":["10","10","10"],"unit":"mm","watertight":true}`}).InsertAndGetId()
				if err != nil {
					t.Fatal(err)
				}
				inputs = append(inputs, QuoteItemInput{ModelID: id, MaterialID: material, Quantity: 1})
			}
			run(t, ctx, svc, inputs)
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// TestModelSourceQuotaBoundary enforces 100 MiB per file and accepts exactly 500 MiB across distinct sources, with customer isolation.
func TestModelSourceQuotaBoundary(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		sizes []int64
		valid bool
		total int64
	}{
		{"single-at-limit", []int64{MaxUploadBytes}, true, MaxUploadBytes},
		{"single-one-byte-over", []int64{MaxUploadBytes + 1}, false, 0},
		{"historical-large-single", []int64{MaxSourceBytes}, false, 0},
		{"five-at-order-limit", []int64{MaxUploadBytes, MaxUploadBytes, MaxUploadBytes, MaxUploadBytes, MaxUploadBytes}, true, MaxSourceBytes},
		{"sixth-source-one-byte-over", []int64{MaxUploadBytes, MaxUploadBytes, MaxUploadBytes, MaxUploadBytes, MaxUploadBytes, 1}, false, 0},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			withQuotaModels(t, scenario.sizes, func(t *testing.T, ctx context.Context, svc Service, inputs []QuoteItemInput) {
				quote, err := svc.Quote(ctx, inputs, false, "")
				if scenario.valid {
					if err != nil || quote.SourceSizeBytes != scenario.total {
						t.Fatalf("exact limit rejected or miscounted: %+v %v", quote, err)
					}
				} else if !bizerr.Is(err, domain.CodeInvalid) {
					t.Fatalf("one extra byte was not rejected: %+v %v", quote, err)
				}
				other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 987654321, DataScope: 4})
				if _, err = svc.Quote(other, inputs, false, ""); !bizerr.Is(err, domain.CodeNotFound) {
					t.Fatalf("size quotation exposed another customer's models: %v", err)
				}
			})
		})
	}
}

// TestDuplicateSelectionsRequireQuantity preserves the per-line cap and counts a source once regardless of quantity.
func TestDuplicateSelectionsRequireQuantity(t *testing.T) {
	withQuotaModels(t, []int64{MaxUploadBytes}, func(t *testing.T, ctx context.Context, svc Service, inputs []QuoteItemInput) {
		inputs[0].Quantity = 10000
		quote, err := svc.Quote(ctx, inputs, false, "")
		if err != nil || quote.SourceSizeBytes != MaxUploadBytes || len(quote.Items) != 1 || quote.GoodsAmountFen != 10000 {
			t.Fatalf("printing quantity multiplied source bytes: %+v %v", quote, err)
		}
		if _, err := svc.Quote(ctx, append(inputs, inputs[0]), false, ""); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("duplicate model and material bypassed the quantity limit: %v", err)
		}
	})
}

// TestSourceQuotaRejectsCorruptSizes checks arithmetic before addition, including metadata that could otherwise overflow int64.
func TestSourceQuotaRejectsCorruptSizes(t *testing.T) {
	for _, size := range []int64{0, -1, MaxUploadBytes + 1, MaxSourceBytes + 1, math.MaxInt64} {
		if _, err := sourceSizeBytes([]*entity.Model{{SizeBytes: 1}, {SizeBytes: size}}); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("invalid source size %d was accepted: %v", size, err)
		}
	}
}

// uploadQuotaAccess makes explicit registration the only exercised actor method in a stream-upload test.
type uploadQuotaAccess struct {
	access.Service
	registered bool
}

func (a uploadQuotaAccess) RegisteredCustomer(context.Context) (int64, error) {
	if !a.registered {
		return 0, domain.RegistrationRequired()
	}
	return 1, nil
}

// uploadQuotaFiles consumes the same stream as the official spooling owner and writes no metadata after a read error.
type uploadQuotaFiles struct {
	filecap.Service
	called int
	stored int
}

func (f *uploadQuotaFiles) Upload(_ context.Context, in filecap.UploadInput) (*filecap.FileInfo, error) {
	f.called++
	if _, err := io.Copy(io.Discard, in.Reader); err != nil {
		return nil, err
	}
	f.stored++
	return &filecap.FileInfo{ID: "official-file", Name: in.Filename, SizeBytes: 999999}, nil
}

// TestUploadQuotaAndRegistration validates early declared-size rejection and actual-stream enforcement with tiny configured budgets.
func TestUploadQuotaAndRegistration(t *testing.T) {
	files := &uploadQuotaFiles{}
	storage := &testStorage{data: make(map[string][]byte)}
	svc, err := New(uploadQuotaAccess{registered: true}, files, storage, testPricing{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if svc.(*serviceImpl).config.MaxBytes != MaxUploadBytes {
		t.Fatal("default single model source budget is not 100 MiB")
	}
	if _, err = New(uploadQuotaAccess{}, files, storage, testPricing{}, Config{MaxBytes: MaxUploadBytes + 1}); err == nil {
		t.Fatal("deployment configuration relaxed the business hard ceiling")
	}
	uploaded, err := svc.Upload(t.Context(), "part.stl", strings.NewReader("real bytes"), MaxUploadBytes)
	if err != nil || uploaded.SizeBytes != int64(len("real bytes")) || uploaded.FileID != "official-file" {
		t.Fatalf("upload size trusted metadata instead of counting bytes: %+v %v", uploaded, err)
	}
	if _, err = svc.Upload(t.Context(), "part.stl", strings.NewReader("small"), MaxUploadBytes+1); !bizerr.Is(err, domain.CodeInvalid) || files.called != 1 {
		t.Fatal("oversized declared upload reached official storage")
	}
	if _, err = svc.Upload(t.Context(), "part.matpart", strings.NewReader("small"), 5); !bizerr.Is(err, domain.CodeInvalid) || files.called != 1 {
		t.Fatal("unsupported format reached official storage")
	}
	limited, err := New(uploadQuotaAccess{registered: true}, files, storage, testPricing{}, Config{MaxBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = limited.Upload(t.Context(), "part.stl", bytes.NewReader([]byte("12345")), 1); !bizerr.Is(err, domain.CodeInvalid) || files.stored != 1 {
		t.Fatal("misdeclared source bypassed actual-stream enforcement")
	}
	if _, err = limited.Upload(t.Context(), "part.stl", bytes.NewReader([]byte("1234")), 4); err != nil || files.stored != 2 {
		t.Fatalf("exact configured stream boundary was rejected: %v", err)
	}
	unregistered, err := New(uploadQuotaAccess{}, files, storage, testPricing{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	before := files.called
	if _, err = unregistered.Upload(t.Context(), "part.stl", strings.NewReader("small"), 5); !bizerr.Is(err, domain.CodeRegistrationRequired) || files.called != before {
		t.Fatal("unregistered account uploaded a model")
	}
	if _, err = unregistered.Register(t.Context(), "any-file"); !bizerr.Is(err, domain.CodeRegistrationRequired) {
		t.Fatal("unregistered account reached model source access")
	}
	// Registration must enforce the same per-file read budget even if a caller bypasses the business upload adapter.
	registration, err := New(uploadQuotaAccess{registered: true}, testFileService{body: []byte("12345")}, storage, testPricing{}, Config{MaxBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registration.Register(t.Context(), "direct-file-center-source"); !bizerr.Is(err, domain.CodeInvalid) || storage.puts != 0 {
		t.Fatal("registration bypassed the source-byte ceiling or archived an oversized input")
	}
}
