// This file verifies that QR downloads cannot select another merchant's storage path or bypass a revoked mapping.

package shopcode

import (
	"context"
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
