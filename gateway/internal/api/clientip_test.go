package api

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// G1 (plans/public-api.md, D1): the client key comes from RemoteAddr, and
// from X-Forwarded-For only when the peer is a trusted proxy.

// keyReq is a GET from remote with one X-Forwarded-For line per xff entry.
func keyReq(remote string, xff ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/auth/login", nil)
	r.RemoteAddr = remote
	for _, v := range xff {
		r.Header.Add("X-Forwarded-For", v)
	}
	return r
}

func TestClientKey(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"untrusted peer, no header", "203.0.113.5:1", nil, "203.0.113.5"},
		{"untrusted peer, header ignored", "203.0.113.5:1", []string{"198.51.100.7"}, "203.0.113.5"},
		{"loopback proxy", "127.0.0.1:1", []string{"198.51.100.7"}, "198.51.100.7"},
		{"docker bridge proxy, rightmost untrusted", "172.18.0.1:1", []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"trusted hop skipped", "127.0.0.1:1", []string{"198.51.100.7, 10.0.0.2"}, "198.51.100.7"},
		{"garbage only", "127.0.0.1:1", []string{"garbage"}, "127.0.0.1"},
		{"trusted peer, no header", "127.0.0.1:1", nil, "127.0.0.1"},
		{"two header lines", "127.0.0.1:1", []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"entry with port", "127.0.0.1:1", []string{"198.51.100.7:4711"}, "198.51.100.7"},
		{"mapped untrusted peer", "[::ffff:198.51.100.7]:1", nil, "198.51.100.7"},
		{"every entry trusted: leftmost", "127.0.0.1:1", []string{"10.0.0.9, 192.168.1.4"}, "10.0.0.9"},
		{"garbage ends the walk at the peer", "127.0.0.1:1", []string{"198.51.100.7, garbage"}, "127.0.0.1"},
		{"garbage ends the walk at the last trusted", "127.0.0.1:1", []string{"garbage, 10.0.0.2"}, "10.0.0.2"},
		{"empty entry skipped", "127.0.0.1:1", []string{"198.51.100.7,,10.0.0.2"}, "198.51.100.7"},
		{"spaces trimmed", "127.0.0.1:1", []string{" 1.1.1.1 , 198.51.100.7 "}, "198.51.100.7"},
		{"mapped trusted entry", "127.0.0.1:1", []string{"198.51.100.7, ::ffff:10.0.0.2"}, "198.51.100.7"},
		{"bracketed IPv6 with port: /64", "127.0.0.1:1", []string{"[2001:db8:1:2::1]:443"}, "2001:db8:1:2::/64"},
		{"mapped trusted peer", "[::ffff:127.0.0.1]:1", []string{"198.51.100.7"}, "198.51.100.7"},
		{"IPv6 loopback peer", "[::1]:1", []string{"198.51.100.7"}, "198.51.100.7"},
		{"ULA peer", "[fd00::5]:1", []string{"198.51.100.8"}, "198.51.100.8"},
	}
	for _, c := range cases {
		r := keyReq(c.remote, c.xff...)
		if got := clientKey(r, DefaultTrustedProxies); got != c.want {
			t.Errorf("%s: clientKey(RemoteAddr %q, X-Forwarded-For %q) = %q, want %q", c.name, c.remote, c.xff, got, c.want)
		}
	}

	// X-Forwarded-Proto and X-Forwarded-Host change nothing.
	r := keyReq("127.0.0.1:1", "198.51.100.7")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-Host", "evil.example")
	if got := clientKey(r, DefaultTrustedProxies); got != "198.51.100.7" {
		t.Errorf("with X-Forwarded-Proto and X-Forwarded-Host: clientKey = %q, want %q", got, "198.51.100.7")
	}
}

// One host owns a whole /64, so two addresses in it share one key.
func TestClientKeyIPv6Prefix(t *testing.T) {
	const want = "2001:db8:1:2::/64"
	for _, remote := range []string{"[2001:db8:1:2:aaaa::1]:1", "[2001:db8:1:2:bbbb::9]:1"} {
		if got := clientKey(keyReq(remote), DefaultTrustedProxies); got != want {
			t.Errorf("clientKey(RemoteAddr %q) = %q, want %q", remote, got, want)
		}
	}
	for _, xff := range []string{"2001:db8:1:2:aaaa::1", "2001:db8:1:2:bbbb::9"} {
		if got := clientKey(keyReq("127.0.0.1:1", xff), DefaultTrustedProxies); got != want {
			t.Errorf("clientKey(127.0.0.1, X-Forwarded-For %q) = %q, want %q", xff, got, want)
		}
	}
}

// A list that does not hold the peer: the header is ignored.
func TestClientKeyOwnTrustedList(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	if got := clientKey(keyReq("127.0.0.1:1", "198.51.100.7"), trusted); got != "127.0.0.1" {
		t.Errorf("trusted [192.0.2.0/24], peer 127.0.0.1, X-Forwarded-For 198.51.100.7: clientKey = %q, want %q", got, "127.0.0.1")
	}
}

// D1 names the default list exactly.
func TestDefaultTrustedProxies(t *testing.T) {
	want := []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
	var got []string
	for _, p := range DefaultTrustedProxies {
		got = append(got, p.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("DefaultTrustedProxies = %q, want %q", got, want)
	}
}

// Guard: no code in the gateway reads X-Forwarded-Proto or X-Forwarded-Host;
// every URL comes from config. Comment lines are skipped.
func TestNoForwardedProtoOrHost(t *testing.T) {
	for _, dir := range []string{".", "../../cmd/gateway"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("no Go files in %s", dir)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range strings.Split(string(b), "\n") {
				l := strings.TrimSpace(line)
				if strings.HasPrefix(l, "//") {
					continue
				}
				low := strings.ToLower(l)
				if strings.Contains(low, "x-forwarded-proto") || strings.Contains(low, "x-forwarded-host") {
					t.Errorf("%s:%d reads a forwarded proto or host header: %s", f, i+1, l)
				}
			}
		}
	}
}
