// This file verifies real registration/geometry/quotations and customer isolation with rollback-only PostgreSQL fixtures.

package modeling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"io"
	"lina-core/pkg/plugin/capability/authcap/authz"
	"lina-core/pkg/plugin/capability/bizctxcap"
	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/model/entity"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/pricing"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const cubeSTL = `solid cube
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 10 10 0
vertex 10 0 0
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 0 10 0
vertex 10 10 0
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 10
vertex 10 0 10
vertex 10 10 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 10
vertex 10 10 10
vertex 0 10 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 10 0 0
vertex 10 0 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 10 0 10
vertex 0 0 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 10 0
vertex 0 10 10
vertex 10 10 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 10 0
vertex 10 10 10
vertex 10 10 0
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 0 0 10
vertex 0 10 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 0 0 0
vertex 0 10 10
vertex 0 10 0
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 10 0 0
vertex 10 10 0
vertex 10 10 10
endloop
endfacet
facet normal 0 0 0
outer loop
vertex 10 0 0
vertex 10 10 10
vertex 10 0 10
endloop
endfacet
endsolid cube
`

type testAuthorization struct{ authz.Service }

func (testAuthorization) HasPermission(context.Context, authz.PermissionKey) (bool, error) {
	return false, nil
}

// BatchHasPermissions keeps roleless customer fixtures equivalent to the host's fixed permission snapshot.
func (testAuthorization) BatchHasPermissions(_ context.Context, keys []authz.PermissionKey) (map[authz.PermissionKey]bool, error) {
	out := make(map[authz.PermissionKey]bool, len(keys))
	for _, key := range keys {
		out[key] = false
	}
	return out, nil
}

type testBiz struct{}

func (testBiz) Current(ctx context.Context) bizctxcap.CurrentContext {
	actor := bizctxcap.CurrentFromContext(ctx)
	if actor.UserID > 0 && actor.Username == "" {
		actor.Username = "13800000000"
	}
	return actor
}

type testFileService struct {
	filecap.Service
	body []byte
}

func (f testFileService) Open(_ context.Context, id filecap.FileID) (*filecap.FileContent, error) {
	if id == "invisible" {
		return nil, domain.NotFound()
	}
	return &filecap.FileContent{Reader: io.NopCloser(bytes.NewReader(f.body)), Filename: "part.stl", SizeBytes: int64(len(f.body))}, nil
}

func (f testFileService) OpenMine(ctx context.Context, id filecap.FileID) (*filecap.FileContent, error) {
	return f.Open(ctx, id)
}

// removedFiles simulates a host source deleted after successful registration.
type removedFiles struct{ filecap.Service }

func (removedFiles) Open(context.Context, filecap.FileID) (*filecap.FileContent, error) {
	return nil, domain.NotFound()
}

type testStorage struct {
	storagecap.Service
	mu   sync.Mutex
	data map[string][]byte
	puts int
}

func (s *testStorage) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	b, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[in.Path]; ok && !in.Overwrite {
		return nil, domain.Conflict()
	}
	s.data[in.Path] = b
	s.puts++
	return &storagecap.PutOutput{}, nil
}
func (s *testStorage) Stat(_ context.Context, in storagecap.StatInput) (*storagecap.StatOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, found := s.data[in.Path]
	return &storagecap.StatOutput{Found: found, Object: &storagecap.Object{Path: in.Path, Size: int64(len(b))}}, nil
}

// BatchStat supplies checkout with metadata for exactly the objects archived by the fixture.
func (s *testStorage) BatchStat(_ context.Context, in storagecap.BatchStatInput) (*storagecap.BatchStatOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &storagecap.BatchStatOutput{}
	for _, path := range in.Paths {
		if data, ok := s.data[path]; ok {
			out.Objects = append(out.Objects, &storagecap.Object{Path: path, Size: int64(len(data))})
		} else {
			out.MissingPaths = append(out.MissingPaths, path)
		}
	}
	return out, nil
}

func (s *testStorage) Get(_ context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.data[in.Path]
	if !ok {
		return &storagecap.GetOutput{}, nil
	}
	return &storagecap.GetOutput{Found: true, Body: io.NopCloser(bytes.NewReader(bytes.Clone(b)))}, nil
}

// TestModelLifecycle proves original archival reuse, actual closed-solid parsing, exact material pricing and tenant-free ownership checks.
func TestModelLifecycle(t *testing.T) {
	link := os.Getenv("L3DP_TEST_DATABASE")
	if link == "" {
		link = "pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp_test?sslmode=disable"
	}
	if err := gdb.AddConfigNode("default", gdb.ConfigNode{Link: link}); err != nil {
		t.Fatal(err)
	}
	actor, err := access.New(testBiz{}, testAuthorization{})
	if err != nil {
		t.Fatal(err)
	}
	storage := &testStorage{data: make(map[string][]byte)}
	svc, err := New(actor, testFileService{body: []byte(cubeSTL)}, storage, testPricing{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := bizctxcap.WithCurrentContext(t.Context(), bizctxcap.CurrentContext{UserID: 430001, DataScope: 4})
	rollback := gerror.New("rollback modeling fixture")
	err = dao.Model.Transaction(ctx, func(ctx context.Context, _ gdb.TX) error {
		// Running assertions in a child test guarantees that the outer fixture returns its rollback marker even on Fatal.
		t.Run("registered model and quotation", func(t *testing.T) {
			registeredAt := time.Now().UTC()
			if _, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "430001", RegisteredAt: &registeredAt}).OnConflict(dao.Customer.Columns().HostUserId).InsertIgnore(); err != nil {
				t.Fatal(err)
			}
			registered, err := svc.Register(ctx, "visible-file")
			if err != nil {
				t.Fatal(err)
			}
			if registered.SizeBytes != int64(len(cubeSTL)) || registered.Filename != "part.stl" {
				t.Fatalf("source size was not counted from the actual registered bytes: %+v", registered)
			}
			again, err := svc.Register(ctx, "visible-file")
			if err != nil || registered.ID != again.ID || storage.puts != 1 {
				t.Fatalf("archive/model not reused: %+v %+v puts=%d err=%v", registered, again, storage.puts, err)
			}
			if _, err = svc.Register(ctx, "invisible"); err == nil {
				t.Fatal("invisible host file accepted")
			}
			svc.(*serviceImpl).files = removedFiles{}
			if err = svc.Process(ctx, registered.ID); err != nil {
				t.Fatal(err)
			}
			model, err := svc.Get(ctx, registered.ID)
			volume, valid := new(big.Rat).SetString(model.Metrics.VolumeCM3)
			if err != nil || model.Status != string(domain.Ready) || !valid || volume.Cmp(big.NewRat(1, 1)) != 0 {
				t.Fatalf("actual STL parsing: %+v %v", model, err)
			}
			if row := recoveryModelRow(t, ctx, model.ID); strings.Contains(row.BaseMetrics, `"repaired"`) {
				t.Fatalf("valid STL acquired repair metadata: %s", row.BaseMetrics)
			}
			materialID, err := dao.Material.Ctx(ctx).Data(do.Material{Code: "modeling-test-material", Name: "PLA", DensityGCm3: "1.240000", PricePerGramFen: "20.000000", PricingParams: `{"weightFactor":"1"}`, Status: domain.Active}).InsertAndGetId()
			if err != nil {
				t.Fatal(err)
			}
			input := []QuoteItemInput{{ModelID: model.ID, MaterialID: materialID, Quantity: 3}}
			quote, err := svc.Quote(ctx, input, false, "")
			if err != nil {
				t.Fatal(err)
			}
			if quote.GoodsAmountFen != 75 || quote.Items[0].EstimatedWeightG != "1.240000" || quote.Items[0].UnitAmountFen != 25 {
				t.Fatalf("exact quote %+v", quote)
			}
			oldSnapshot := string(quote.Items[0].PricingSnapshot)
			if _, err = dao.Material.Ctx(ctx).Where(do.Material{Id: materialID}).Data(do.Material{PricePerGramFen: "40.000000"}).Update(); err != nil {
				t.Fatal(err)
			}
			newer, err := svc.Quote(ctx, input, false, "")
			if err != nil || newer.GoodsAmountFen != 150 || string(quote.Items[0].PricingSnapshot) != oldSnapshot {
				t.Fatal("repricing changed returned snapshot or used stale prices", err)
			}
			other := bizctxcap.WithCurrentContext(ctx, bizctxcap.CurrentContext{UserID: 430002, DataScope: 4})
			if _, err = svc.Get(other, registered.ID); err == nil {
				t.Fatal("cross-customer geometry was exposed")
			}
			if page, err := svc.List(other, 1, 100, registered.ID); err != nil || page.Total != 0 || len(page.Items) != 0 {
				t.Fatalf("batch exposed another customer's model: %+v %v", page, err)
			}
			if page, err := svc.List(ctx, 1, 100, registered.ID, registered.ID); err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != registered.ID {
				t.Fatalf("model batch missed the owned model or duplicated it: %+v %v", page, err)
			}
			if page, err := svc.List(ctx, 1, 100, registered.ID+1); err != nil || page.Total != 0 {
				t.Fatalf("model batch ignored the ID filter: %+v %v", page, err)
			}
			if _, err := svc.List(ctx, 1, 100, 0); err == nil {
				t.Fatal("nonpositive model filter accepted")
			}
			oversized := make([]int64, 101)
			for i := range oversized {
				oversized[i] = int64(i) + 1
			}
			if _, err := svc.List(ctx, 1, 100, oversized...); err == nil {
				t.Fatal("oversized model filter accepted")
			}
			if _, err = svc.Quote(other, input, false, ""); err == nil {
				t.Fatal("cross-customer model was quoted")
			}
			if _, err = dao.Material.Ctx(ctx).Where(do.Material{Id: materialID}).Data(do.Material{Status: domain.Disabled}).Update(); err != nil {
				t.Fatal(err)
			}
			if _, err = svc.Quote(ctx, input, false, ""); err == nil {
				t.Fatal("disabled material was quoted")
			}
			page, err := svc.List(ctx, 1, 1)
			if err != nil || len(page.Items) != 1 || page.Total != 1 {
				t.Fatalf("bounded model page %+v %v", page, err)
			}
		})
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// TestQuoteRoundingAndRejection proves half-fen rounding and protects against non-solid or unavailable model rows.
func TestQuoteRoundingAndRejection(t *testing.T) {
	now := time.Now().UTC()
	metrics := Metrics{VolumeCM3: "1", DimensionsMM: [3]string{"10", "10", "10"}, Unit: "mm", Watertight: true}
	raw, err := json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	model := &entity.Model{Id: 1, Extension: "stl", ArchiveStoragePath: "models/1/source", ArchivedAt: &now, BaseMetrics: string(raw)}
	material := &entity.Material{Id: 1, DensityGCm3: "1", PricePerGramFen: "0.5", PricingParams: `{"weightFactor":"1"}`}
	item, err := quoteLine(QuoteItemInput{ModelID: 1, MaterialID: 1, Quantity: 3}, model, material, 0)
	if err != nil || item.UnitAmountFen != 1 || item.GoodsAmountFen != 3 {
		t.Fatalf("half-up quote %+v %v", item, err)
	}
	material.PricePerGramFen = "99999999999999999999"
	if _, err = quoteLine(QuoteItemInput{Quantity: 10000}, model, material, 0); err == nil {
		t.Fatal("monetary overflow accepted")
	}
	material.PricePerGramFen = "1"
	model.ArchiveStoragePath = ""
	if _, err = quoteLine(QuoteItemInput{Quantity: 1}, model, material, 0); err == nil {
		t.Fatal("unarchived model accepted")
	}
	if _, err = readSource(io.NopCloser(strings.NewReader("over budget")), 2); err == nil {
		t.Fatal("resource budget bypassed")
	}
}

// testPricing injects a zero policy into model tests without creating a second runtime config owner.
type testPricing struct {
	pricing.Service
	policy pricing.Policy
}

func (p testPricing) GetPublic(context.Context) (pricing.Policy, error) {
	if p.policy.StandardFirstWeightG == 0 {
		return pricing.Policy{StandardFirstWeightG: 1000, StandardExtraWeightG: 1000, ExpressFirstWeightG: 1000, ExpressExtraWeightG: 1000}, nil
	}
	return p.policy, nil
}
