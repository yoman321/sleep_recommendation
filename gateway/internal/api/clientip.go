package api

import (
	"net/http"
	"net/netip"
)

// DefaultTrustedProxies: stub for the public-api gates.
var DefaultTrustedProxies []netip.Prefix

// clientKey: stub for the public-api gates.
func clientKey(r *http.Request, trusted []netip.Prefix) string { return "" }
