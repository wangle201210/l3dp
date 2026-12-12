// This file generates collision-resistant public business numbers without exposing database sequence IDs.

package domain

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// Number combines a domain prefix, UTC time and random suffix; uniqueness remains enforced by the database.
func Number(prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", Unavailable(err)
	}
	return prefix + time.Now().UTC().Format("20060102150405") + hex.EncodeToString(b[:]), nil
}

// IsDemoNumber identifies fixture order and gateway references that must stay local.
func IsDemoNumber(number string) bool {
	return strings.HasPrefix(number, "DEMO_") || strings.HasPrefix(number, "L3DP_DEMO_")
}
