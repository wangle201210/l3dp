// These tests ensure only the configured H5 URL can be signed and no caller can select another account.

package wxauth

import (
	"context"
	"strings"
	"testing"

	"lina-core/pkg/bizerr"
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

// TestShareSignatureScope checks anonymous sharing, preserving entry bytes across WeChat redirects.
func TestShareSignatureScope(t *testing.T) {
	const (
		origin = "https://print.example.invalid"
		entry  = origin + "/x/l3dp/h5"
	)
	signer := &addressSigner{}
	s := &serviceImpl{access: addressActor{denied: true}, remote: signer, config: Config{SiteURL: origin + "/", AppID: "wx-test", AppSecret: "test"}}
	for _, invalid := range []string{
		"", "http://print.example.invalid/x/l3dp/h5", "//print.example.invalid/x/l3dp/h5",
		"https://user:password@print.example.invalid/x/l3dp/h5", "https://print.example.invalid@other.invalid/x/l3dp/h5",
		origin + ".other.invalid/x/l3dp/h5", origin + ":443/x/l3dp/h5", origin + "/x/l3dp/%685",
		entry + "/../admin", entry + "/", entry + "#/orders", entry + "?from=a\\b",
		entry + "?token=secret", entry + "?from=wx&redirect=https%3A%2F%2Fother.invalid",
		entry + "?from=wx%0A", entry + "?from=%zz", entry + "?from=" + strings.Repeat("a", 4096),
	} {
		if _, err := s.ShareSignature(t.Context(), invalid); !bizerr.Is(err, domain.CodeInvalid) {
			t.Errorf("invalid public URL accepted: %q, error=%v", invalid, err)
		}
	}
	if _, err := s.AddressSignature(t.Context(), entry); !bizerr.Is(err, domain.CodeDenied) || len(signer.urls) != 0 {
		t.Fatalf("unexpected signing before validation, calls=%d err=%v", len(signer.urls), err)
	}
	for i, url := range []string{
		entry, entry + "?shopCode=SHOP_1&from=wx%2Btest&from=a+b&isappinstalled=0",
		entry + "?handoff=elh_%2b%26%3F%23&shopCode=S", entry + "?payOrder=22&code=s%2B1&state=pay123",
		entry + "?wechatProfile=ready", entry + "?authError=wechat_login_failed", entry + "?scene=1&wxfrom=2&clicktime=3&enterid=4&wx_header=0",
	} {
		cfg, err := s.ShareSignature(t.Context(), url)
		if err != nil || cfg.AppID != "wx-test" || len(signer.urls) != i+1 || signer.urls[i] != url {
			t.Fatalf("unexpected signing for %q: %v", url, err)
		}
	}
	before := len(signer.urls)
	s.config.AppSecret = ""
	if _, err := s.ShareSignature(t.Context(), entry); !bizerr.Is(err, domain.CodeUnavailable) || len(signer.urls) != before {
		t.Fatal("unconfigured signature service should be unavailable")
	}
}
