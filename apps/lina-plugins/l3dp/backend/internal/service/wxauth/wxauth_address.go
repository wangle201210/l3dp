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

// signaturePage checks the same deployment and URL boundary for both JS-SDK operations.
func (s *serviceImpl) signaturePage(pageURL string) (*url.URL, error) {
	origin, err := h5url.Site(s.config.SiteURL)
	if err != nil || s.config.AppID == "" || s.config.AppSecret == "" {
		return nil, domain.Unavailable(nil)
	}
	if len(pageURL) > 4096 || strings.ContainsAny(pageURL, "#\\ \t\r\n") {
		return nil, domain.Invalid()
	}
	page, err := url.Parse(pageURL)
	if err != nil || page.User != nil || page.Opaque != "" || page.Scheme != origin.Scheme || page.Host != origin.Host || page.EscapedPath() != "/x/l3dp/h5" {
		return nil, domain.Invalid()
	}
	return page, nil
}

// AddressSignature follows the same identity boundary as the customer's address book.
func (s *serviceImpl) AddressSignature(ctx context.Context, pageURL string) (integration.WechatAddressConfig, error) {
	if _, err := s.signaturePage(pageURL); err != nil {
		return integration.WechatAddressConfig{}, err
	}
	if _, err := s.access.Customer(ctx); err != nil {
		return integration.WechatAddressConfig{}, err
	}
	return s.remote.WechatAddressSignature(ctx, pageURL)
}

// ShareSignature is available before login. Only the H5 entry's own query keys
// and WeChat attribution keys may be present. Never sign a reconstructed URL.
func (s *serviceImpl) ShareSignature(ctx context.Context, pageURL string) (integration.WechatAddressConfig, error) {
	page, err := s.signaturePage(pageURL)
	if err != nil {
		return integration.WechatAddressConfig{}, err
	}
	query, err := url.ParseQuery(page.RawQuery)
	if err != nil {
		return integration.WechatAddressConfig{}, domain.Invalid()
	}
	for key, values := range query {
		switch key {
		case "shopCode", "handoff", "authError", "wechatProfile", "payOrder", "code", "state",
			"from", "wxfrom", "isappinstalled", "scene", "subscene", "clicktime", "enterid",
			"wx_header", "sharer_shareinfo", "sharer_shareinfo_first":
		default:
			return integration.WechatAddressConfig{}, domain.Invalid()
		}
		for _, value := range values {
			if strings.ContainsAny(value, "\x00\r\n") {
				return integration.WechatAddressConfig{}, domain.Invalid()
			}
		}
	}
	return s.remote.WechatAddressSignature(ctx, pageURL)
}
