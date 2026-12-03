// Package h5url builds only plugin-owned H5 URLs from deployment configuration.
package h5url

import (
	"net"
	"net/url"
	"regexp"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
)

var codePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
var versionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)

// ValidShopCode accepts the stored shop-code alphabet, never arbitrary query or redirect content.
func ValidShopCode(value string) bool { return codePattern.MatchString(value) }

// Site validates an explicit deployment origin. HTTP is allowed only for local development.
func Site(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, domain.Unavailable(nil)
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "http" || (u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return nil, domain.Unavailable(nil)
		}
	}
	u.Path = ""
	return u, nil
}

// Landing is the stable merchant QR entry; it never includes tokens or a client-selected URL.
func Landing(site, shopCode string) (string, error) {
	u, err := Site(site)
	if err != nil {
		return "", err
	}
	if !ValidShopCode(shopCode) {
		return "", domain.Invalid()
	}
	u.Path = "/x/l3dp/h5"
	u.RawQuery = url.Values{"shopCode": {shopCode}}.Encode()
	return u.String(), nil
}

// AssetBase returns only a validated manifest-version static resource prefix, never a business navigation destination.
func AssetBase(version string) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", domain.Invalid()
	}
	return "/x-assets/l3dp/" + version + "/client/", nil
}

// Client builds the stable H5 destination; only server-issued handoff values may be supplied.
func Client(shopCode, handoff string) (string, error) {
	if (shopCode != "" && !ValidShopCode(shopCode)) || len(handoff) > 128 || strings.ContainsAny(handoff, "\r\n") {
		return "", domain.Invalid()
	}
	u := url.URL{Path: "/x/l3dp/h5", Fragment: "/"}
	q := make(url.Values)
	if shopCode != "" {
		q.Set("shopCode", shopCode)
	}
	if handoff != "" {
		q.Set("handoff", handoff)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
