// This file proves only deployment-approved proxy peers influence the H5 payer address.
package payment

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestPayerIPTrustBoundary(t *testing.T) {
	s := &serviceImpl{trustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8:1::/48")}}
	for _, tt := range []struct {
		name, peer string
		xff        []string
		want       string
		bad        bool
	}{
		{"untrusted ignores forged chain", "203.0.113.4:1234", []string{"1.2.3.4"}, "203.0.113.4", false},
		{"trusted chain walks right", "10.1.1.1:443", []string{"1.2.3.4, 203.0.113.5, 10.1.1.2"}, "203.0.113.5", false},
		{"multiple forwarding lines", "10.1.1.1:443", []string{"1.2.3.4", "203.0.113.6"}, "203.0.113.6", false},
		{"trusted peer no forwarding", "10.1.1.1:443", nil, "10.1.1.1", false},
		{"ipv6 peer", "[2001:db8::2]:1234", []string{"1.2.3.4"}, "2001:db8::2", false},
		{"mapped ipv4", "[::ffff:203.0.113.4]:1234", nil, "203.0.113.4", false},
		{"invalid trusted forwarding", "10.1.1.1:443", []string{"not-an-address"}, "", true},
		{"invalid socket peer", "host.invalid:1234", nil, "", true},
		{"unbounded chain", "10.1.1.1:443", []string{strings.Repeat("1.1.1.1,", 1000)}, "", true},
		{"no socket port", "203.0.113.4", nil, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			headers := make(http.Header)
			headers["X-Forwarded-For"] = tt.xff
			headers.Set("X-Real-IP", "6.6.6.6")
			got, err := s.PayerIP(t.Context(), tt.peer, headers)
			if tt.bad {
				if err == nil {
					t.Fatalf("untrusted address accepted %s", got)
				}
			} else if err != nil || got != tt.want {
				t.Fatalf("got=%s want=%s err=%v", got, tt.want, err)
			}
		})
	}
}
