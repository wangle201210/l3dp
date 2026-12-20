// These tests ensure only the configured H5 URL can be signed and no caller can select another account.

package wxauth

import (
	"context"
	"testing"

	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/service/access"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

type addressActor struct {
	access.Service
	denied bool
}

func (a addressActor) Customer(context.Context) (int64, error) {
	if a.denied {
		return 0, domain.Denied()
	}
	return 10, nil
}

type addressSigner struct {
	integration.Service
	urls []string
}

func (s *addressSigner) WechatAddressSignature(_ context.Context, page string) (integration.WechatAddressConfig, error) {
	s.urls = append(s.urls, page)
	return integration.WechatAddressConfig{AppID: "wx-test"}, nil
}

// TestAddressScope checks exact page binding, preserved query bytes and early denials before outbound I/O.
func TestAddressScope(t *testing.T) {
	const base = "https://print.example.invalid"
	signer := &addressSigner{}
	s := &serviceImpl{access: addressActor{}, remote: signer, config: Config{AppID: "wx-test", AppSecret: "test", SiteURL: base + "/"}}
	for _, bad := range []string{"", base + ".evil/x/l3dp/h5", "https://other@print.example.invalid/x/l3dp/h5", base + ":443/x/l3dp/h5", "http://print.example.invalid/x/l3dp/h5", base + "/x/l3dp/h5#/", base + "/x/l3dp/h5/../admin", base + "/x/l3dp/%685", base + "/admin", base + "/x/l3dp/h5?x=\n"} {
		if _, err := s.AddressSignature(t.Context(), bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	s.access = addressActor{denied: true}
	if _, err := s.AddressSignature(t.Context(), base+"/x/l3dp/h5"); err == nil || len(signer.urls) != 0 {
		t.Fatal("unauthorized signing")
	}
	s.access = addressActor{}
	raw := base + "/x/l3dp/h5?z=1%2b2&a=abc+123&z=3"
	if cfg, err := s.AddressSignature(t.Context(), raw); err != nil || cfg.AppID != "wx-test" || len(signer.urls) != 1 || signer.urls[0] != raw {
		t.Fatal("page changed", err)
	}
}
