// These tests exercise file ownership and archive bounds using in-memory storage and a rollback-only order.

package painting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"lina-core/pkg/bizerr"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/dao"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/model/do"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// actor simulates one published access decision at a time.
type actor struct {
	access.Service
	customer int64
	platform bool
}

func (a *actor) RegisteredCustomer(context.Context) (int64, error) {
	if a.customer <= 0 {
		return 0, domain.RegistrationRequired()
	}
	return a.customer, nil
}

func (a *actor) Operator(_ context.Context, permission string) (string, error) {
	if !a.platform || permission != "l3dp:orders:read" {
		return "", domain.Denied()
	}
	return "123", nil
}

// archive rejects overwrites and only returns requested logical object paths.
type archive struct {
	storagecap.Service
	objects        map[string][]byte
	batches, reads int
}

func (a *archive) Put(_ context.Context, in storagecap.PutInput) (*storagecap.PutOutput, error) {
	if in.Overwrite || a.objects[in.Path] != nil {
		return nil, domain.Conflict()
	}
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	a.objects[in.Path] = data
	return &storagecap.PutOutput{}, nil
}

func (a *archive) BatchStat(_ context.Context, in storagecap.BatchStatInput) (*storagecap.BatchStatOutput, error) {
	a.batches++
	out := &storagecap.BatchStatOutput{}
	for _, path := range in.Paths {
		if data := a.objects[path]; data != nil {
			out.Objects = append(out.Objects, &storagecap.Object{Path: path, Size: int64(len(data))})
		}
	}
	return out, nil
}

func (a *archive) Get(_ context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	a.reads++
	data, ok := a.objects[in.Path]
	if !ok {
		return &storagecap.GetOutput{}, nil
	}
	return &storagecap.GetOutput{Found: true, Body: io.NopCloser(bytes.NewReader(data))}, nil
}

// testImages generates two small, independently decodable images.
func testImages(t *testing.T) ([]byte, []byte) {
	t.Helper()
	var (
		raster = image.NewRGBA(image.Rect(0, 0, 5, 5))
		p, j   bytes.Buffer
	)
	if err := png.Encode(&p, raster); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, raster, nil); err != nil {
		t.Fatal(err)
	}
	return p.Bytes(), j.Bytes()
}

// TestUploadBounds checks registration before I/O, real bytes, type mismatch and damaged data.
func TestUploadBounds(t *testing.T) {
	var (
		ctx   = t.Context()
		owner = &actor{}
		a     = &archive{objects: make(map[string][]byte)}
	)
	svc, err := New(owner, a)
	if err != nil {
		t.Fatal(err)
	}
	p, j := testImages(t)
	if _, err = svc.Upload(ctx, "p.png", bytes.NewReader(p), 0); !bizerr.Is(err, domain.CodeRegistrationRequired) {
		t.Fatalf("unregistered: %v", err)
	}
	owner.customer = 1
	bounded := make([]byte, MaxImageBytes+1)
	copy(bounded, p)
	for _, bad := range [][]byte{nil, j, []byte("<svg/>"), p[:len(p)-7], bounded} {
		if _, err = svc.Upload(ctx, "p.png", bytes.NewReader(bad), 1); !bizerr.Is(err, domain.CodeInvalid) {
			t.Fatalf("bad input size %d: %v", len(bad), err)
		}
	}
	if len(a.objects) > 0 {
		t.Fatal("invalid images persisted")
	}
	if _, err = svc.Upload(ctx, "p.PNG", bytes.NewReader(bounded[:MaxImageBytes]), MaxImageBytes); err != nil {
		t.Fatal(err)
	}
	id, err := svc.Upload(ctx, "j.JPEG", bytes.NewReader(j), int64(len(j)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.objects["painting/1/"+id], j) {
		t.Fatal("archived bytes changed")
	}
}

// TestValidateReferences checks batch ownership, cross-customer reads and substitution of ordinary files.
func TestValidateReferences(t *testing.T) {
	var (
		ctx   = t.Context()
		owner = &actor{customer: 12}
		a     = &archive{objects: make(map[string][]byte)}
	)
	svc, err := New(owner, a)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := testImages(t)
	ids := make([]string, 3)
	for i := range ids {
		ids[i], err = svc.Upload(ctx, "pic.png", bytes.NewReader(p), int64(len(p)))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range [][]string{{ids[0], ids[1], ids[2], strings.Repeat("a", 32)}, {ids[0], ids[0]}, {"01"}, {"../1"}, {"0"}, {""}, {strings.Repeat("F", 32)}, {strings.Repeat("/", 32)}} {
		if err = svc.Validate(ctx, bad); !bizerr.Is(err, domain.CodeInvalid) {
			t.Errorf("accepted %v: %v", bad, err)
		}
	}
	if err = svc.Validate(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err = svc.Validate(ctx, ids); err != nil {
		t.Fatal(err)
	}
	if a.batches != 1 || a.reads != 0 {
		t.Fatal("expected a single archive batch")
	}
	if err = svc.Validate(ctx, []string{ids[0], strings.Repeat("a", 32)}); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatal("missing archive accepted")
	}
	owner.customer = 13
	if err = svc.Validate(ctx, ids); !bizerr.Is(err, domain.CodeNotFound) {
		t.Fatal("other customer's archive accepted")
	}
	owner.customer = 0
	if _, err = svc.Image(ctx, 1, 1, true); !bizerr.Is(err, domain.CodeDenied) {
		t.Errorf("unauthorized operator: %v", err)
	}
	if _, err = svc.Image(ctx, 1, 1, false); !bizerr.Is(err, domain.CodeRegistrationRequired) {
		t.Errorf("unauthorized customer: %v", err)
	}
	if a.reads != 0 {
		t.Fatal("unauthorized caller read the archive")
	}
}

// TestOrderImageScope proves ordinal selection and owner filtering with a rollback-only order.
func TestOrderImageScope(t *testing.T) {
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
	rollback := gerror.New("rollback painting reference fixture")
	err := dao.Order.Transaction(t.Context(), func(ctx context.Context, _ gdb.TX) error {
		cid, err := dao.Customer.Ctx(ctx).Data(do.Customer{HostUserId: "painting-reference-fixture"}).InsertAndGetId()
		if err != nil {
			return err
		}
		ids := []string{strings.Repeat("a", 32), strings.Repeat("b", 32)}
		refs, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		order, err := dao.Order.Ctx(ctx).Data(do.Order{OrderNo: "painting-reference-fixture", CustomerId: cid, Status: domain.PendingPainting, Painting: true, PaintingFileIds: string(refs), ReceiverSnapshot: "{}", GoodsAmountFen: 1000, TotalAmountFen: 1000, IdempotencyKey: "painting-reference-fixture", RequestHash: strings.Repeat("e", 64)}).InsertAndGetId()
		if err != nil {
			return err
		}
		p, j := testImages(t)
		owner := &actor{customer: cid}
		a := &archive{objects: map[string][]byte{archivePath(cid, ids[0]): p, archivePath(cid, ids[1]): j}}
		svc, err := New(owner, a)
		if err != nil {
			return err
		}
		got, err := svc.Image(ctx, order, 2, false)
		if err != nil || got.Mime != "image/jpeg" || !bytes.Equal(got.Data, j) {
			t.Errorf("owner JPEG: %s %v", got.Mime, err)
		}
		for _, i := range []int{0, 3, 4} {
			if _, err = svc.Image(ctx, order, i, false); err == nil {
				t.Errorf("invalid ordinal %d accepted", i)
			}
		}
		owner.customer = cid + 1
		if _, err = svc.Image(ctx, order, 1, false); !bizerr.Is(err, domain.CodeNotFound) || a.reads != 1 {
			t.Errorf("other customer: %v, %d reads", err, a.reads)
		}
		owner.customer = 0
		owner.platform = true
		got, err = svc.Image(ctx, order, 1, true)
		if err != nil || got.Mime != "image/png" || !bytes.Equal(got.Data, p) {
			t.Errorf("platform PNG: %s %v", got.Mime, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
