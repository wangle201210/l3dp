// This file checks fixed-origin URL construction independently from OAuth and QR encoding.
package h5url

import "testing"

// TestClientUsesStableEntry keeps business navigation independent of the static asset publication version.
func TestClientUsesStableEntry(t *testing.T) {
	for _, scenario := range []struct{ shop, handoff, want string }{
		{"", "", "/x/l3dp/h5#/"},
		{"SHOP_1", "elh_owner", "/x/l3dp/h5?handoff=elh_owner&shopCode=SHOP_1#/"},
		{"", "elh_+&?#", "/x/l3dp/h5?handoff=elh_%2B%26%3F%23#/"},
	} {
		got, err := Client(scenario.shop, scenario.handoff)
		if err != nil || got != scenario.want {
			t.Fatalf("business URL contains an asset version or changed controlled query: %q %v", got, err)
		}
	}
}

// TestClientRejectsUncontrolledQueryValues retains the shop and server-issued handoff validation boundary.
func TestClientRejectsUncontrolledQueryValues(t *testing.T) {
	for _, scenario := range []struct{ shop, handoff string }{
		{"//evil.invalid", ""}, {"S&redirect=evil", ""}, {"../", ""}, {"", "handoff\r\nLocation:evil"}, {"", string(make([]byte, 129))},
	} {
		if _, err := Client(scenario.shop, scenario.handoff); err == nil {
			t.Fatal("unsafe business navigation query was accepted")
		}
	}
}

// TestAssetBaseAcceptsOnlyPublicationVersions prevents version values from choosing paths, queries or another origin.
func TestAssetBaseAcceptsOnlyPublicationVersions(t *testing.T) {
	for _, version := range []string{"v0.4.0", "v1.2.3-rc.1", "v1.2.3+build.1"} {
		base, err := AssetBase(version)
		if err != nil || base != "/x-assets/l3dp/"+version+"/client/" {
			t.Fatalf("valid asset publication rejected: %q %v", base, err)
		}
	}
	for _, version := range []string{"", "1.2.3", "../", "v1.2.3/../", "v1.2.3?redirect=evil", "v1.2.3#fragment", "v1.2.3%2Fasset", "https://evil.invalid"} {
		if _, err := AssetBase(version); err == nil {
			t.Fatalf("unsafe asset publication version accepted: %q", version)
		}
	}
}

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
