// This file verifies that QR downloads cannot select another merchant's storage path or bypass a revoked mapping.

package shopcode

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"lina-core/pkg/plugin/capability/filecap"
	"lina-core/pkg/plugin/capability/storagecap"
	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
)

// mappedActor exposes only the authenticated shop mapping exercised by this test.
type mappedActor struct {
	access.Service
	shopID int64
	denied bool
}

func (a mappedActor) Shop(context.Context) (int64, error) {
	if a.denied {
		return 0, domain.Denied()
	}
	return a.shopID, nil
}

// publicationStorage observes access to the official plugin-scoped storage contract.
type publicationStorage struct {
	storagecap.Service
	get func(context.Context, storagecap.GetInput) (*storagecap.GetOutput, error)
}

func (s publicationStorage) Get(ctx context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
	return s.get(ctx, in)
}

// TestMineScopedPublication checks the mapped actor gate and the per-object download limit without a database.
func TestMineScopedPublication(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		denied  bool
		found   bool
		content string
		wantOK  bool
	}{
		{"own publication", false, true, "published-image", true},
		{"revoked merchant", true, true, "published-image", false},
		{"missing image", false, false, "", false},
		{"oversized publication", false, true, strings.Repeat("x", 2*1024*1024+1), false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			reads := 0
			store := publicationStorage{get: func(_ context.Context, in storagecap.GetInput) (*storagecap.GetOutput, error) {
				reads++
				if in.Path != "shops/42/qrcode-7.png" {
					t.Fatalf("download escaped mapped shop: %+v", in)
				}
				return &storagecap.GetOutput{Found: scenario.found, Body: io.NopCloser(strings.NewReader(scenario.content))}, nil
			}}
			svc, err := New(mappedActor{shopID: 42, denied: scenario.denied}, struct{ filecap.Service }{}, store, Config{SiteURL: "http://127.0.0.1:15667"})
			if err != nil {
				t.Fatal(err)
			}
			var result Image
			if scenario.denied {
				result, err = svc.Mine(t.Context())
			} else {
				result, err = svc.(*serviceImpl).readCopy(t.Context(), path(42, "7"))
			}
			if scenario.wantOK {
				if err != nil || string(result.Bytes) != scenario.content || result.ContentType != "image/png" {
					t.Fatalf("own code read failed: %+v %v", result, err)
				}
			} else if err == nil || len(result.Bytes) != 0 {
				t.Fatalf("inaccessible content returned: %+v %v", result, err)
			}
			if scenario.denied && reads != 0 {
				t.Fatal("revoked mapping still read storage")
			}
		})
	}
}

// TestBrandedShopCode checks the full logo, its white backing and a clear border for short and long codes.
func TestBrandedShopCode(t *testing.T) {
	service, err := New(mappedActor{}, struct{ filecap.Service }{}, publicationStorage{}, Config{SiteURL: "https://sly.scyytc.com"})
	if err != nil {
		t.Fatal(err)
	}
	s := service.(*serviceImpl)
	for _, code := range []string{"A", "SHOP_001", strings.Repeat("x", 32)} {
		raw, err := s.bitmap(code)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil || img.Bounds() != image.Rect(0, 0, 512, 512) {
			t.Fatalf("invalid shop PNG: %v", err)
		}
		var mark, word int
		for y := range 512 {
			for x := range 512 {
				r, g, b, a := img.At(x, y).RGBA()
				white := r == 65535 && g == 65535 && b == 65535 && a == 65535
				if min(x, y, 511-x, 511-y) < 32 && !white {
					t.Fatalf("missing outer white margin at %d,%d", x, y)
				}
				if x >= 219 && x < 293 && (y == 216 || y == 295) && !white {
					t.Fatal("missing white logo backing")
				}
				if b > r+8000 && b > g {
					if x < 203 || x >= 309 || y < 203 || y >= 309 {
						t.Fatal("brand color outside central panel")
					}
					if x < 256 {
						mark++
					} else {
						word++
					}
				}
			}
		}
		if mark < 200 || word < 80 {
			t.Fatalf("logo or text missing: %d, %d", mark, word)
		}
	}
	if _, err = s.bitmap("BAD&shopCode=X"); err == nil {
		t.Fatal("invalid shop code accepted")
	}
}
