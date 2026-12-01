// This file derives H5 payer addresses without trusting arbitrary forwarding headers.
package payment

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"lina-plugin-l3dp/backend/internal/domain"
)

// trusted reports only deployment-approved transport peers, never client claims.
func (s *serviceImpl) trusted(ip netip.Addr) bool {
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// PayerIP walks X-Forwarded-For from right to left only when the socket peer is trusted.
// Reverse proxies must append/replace X-Forwarded-For; X-Real-IP and other client headers are ignored.
func (s *serviceImpl) PayerIP(_ context.Context, remoteAddr string, headers http.Header) (string, error) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return "", domain.Invalid()
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || peer.Zone() != "" || peer.IsUnspecified() || peer.IsMulticast() {
		return "", domain.Invalid()
	}
	peer = peer.Unmap()
	if !s.trusted(peer) {
		return peer.String(), nil
	}
	forwarded := strings.Join(headers.Values("X-Forwarded-For"), ",")
	if forwarded == "" {
		return peer.String(), nil
	}
	if len(forwarded) > 2048 {
		return "", domain.Invalid()
	}
	parts := strings.Split(forwarded, ",")
	if len(parts) > 32 {
		return "", domain.Invalid()
	}
	for i := len(parts) - 1; i >= 0 && s.trusted(peer); i-- {
		peer, err = netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil || peer.Zone() != "" || peer.IsUnspecified() || peer.IsMulticast() {
			return "", domain.Invalid()
		}
		peer = peer.Unmap()
	}
	return peer.String(), nil
}
