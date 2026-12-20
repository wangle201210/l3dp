// This file restricts JS-SDK signatures to the canonical H5 address on the configured deployment.
// Do not rebuild or reorder a valid URL's query: WeChat verifies the original bytes.

package wxauth

import (
	"context"
	"net/url"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
	"lina-plugin-l3dp/backend/internal/h5url"
	"lina-plugin-l3dp/backend/internal/service/integration"
)

// AddressSignature follows the same identity boundary as the customer's address book.
func (s *serviceImpl) AddressSignature(ctx context.Context, pageURL string) (integration.WechatAddressConfig, error) {
	var empty integration.WechatAddressConfig
	origin, err := h5url.Site(s.config.SiteURL)
	if err != nil || s.config.AppID == "" || s.config.AppSecret == "" {
		return empty, domain.Unavailable(nil)
	}
	if len(pageURL) > 4096 || strings.ContainsAny(pageURL, "#\\ \t\r\n") {
		return empty, domain.Invalid()
	}
	page, err := url.Parse(pageURL)
	if err != nil || page.User != nil || page.Opaque != "" || page.Scheme != origin.Scheme || page.Host != origin.Host || page.EscapedPath() != "/x/l3dp/h5" {
		return empty, domain.Invalid()
	}
	if _, err = s.access.Customer(ctx); err != nil {
		return empty, err
	}
	return s.remote.WechatAddressSignature(ctx, pageURL)
}
