// This file checks fixed-origin URL construction independently from OAuth and QR encoding.
package h5url

import "testing"

func TestFixedH5OriginAndShopCodes(t *testing.T) {
	for _, origin := range []string{"", "https://user:secret@example.invalid", "https://example.invalid/path", "https://example.invalid?redirect=evil", "https://example.invalid#fragment", "http://example.invalid", "javascript:alert(1)", "//example.invalid"} {
		if _, err := Landing(origin, "SHOP_1"); err == nil {
			t.Fatalf("unsafe deployment origin accepted %q", origin)
		}
	}
	for _, origin := range []string{"https://print.example.invalid", "http://127.0.0.1:15667", "http://localhost:15667", "http://[::1]:15667"} {
		if _, err := Landing(origin, "SHOP_1"); err != nil {
			t.Fatalf("valid explicit origin rejected %q %v", origin, err)
		}
	}
	for _, code := range []string{"", "../", "x&redirect=evil", "https://evil.invalid", "门店", "shop\nLocation:evil", "012345678901234567890123456789012"} {
		if _, err := Landing("https://print.example.invalid", code); err == nil {
			t.Fatalf("unsafe shop code accepted %q", code)
		}
	}
}
