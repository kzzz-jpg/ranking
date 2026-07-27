package netutil

import (
	"net"
	"net/url"
	"testing"
)

func TestIsBlocked(t *testing.T) {
	cases := []struct {
		ip           string
		allowPrivate bool
		want         bool
	}{
		{"169.254.169.254", false, true}, // cloud metadata, always blocked
		{"169.254.169.254", true, true},  // still blocked when allowPrivate
		{"127.0.0.1", false, true},       // loopback blocked by default
		{"127.0.0.1", true, false},       // loopback allowed for tests/LAN
		{"10.0.0.5", false, true},        // private blocked by default
		{"10.0.0.5", true, false},        // private allowed when opted in
		{"192.168.1.1", false, true},
		{"172.16.0.1", false, true},
		{"8.8.8.8", false, false}, // public allowed
		{"8.8.8.8", true, false},
		{"::1", false, true},       // IPv6 loopback
		{"fd00::1", false, true},   // IPv6 ULA
		{"0.0.0.0", false, true},   // unspecified
		{"224.0.0.1", false, true}, // multicast
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("parse %s", c.ip)
		}
		if got := isBlocked(ip, c.allowPrivate); got != c.want {
			t.Errorf("isBlocked(%s, allowPrivate=%v) = %v, want %v", c.ip, c.allowPrivate, got, c.want)
		}
	}
}

func TestCheckURL(t *testing.T) {
	cases := []struct {
		raw  string
		want bool // true = valid
	}{
		{"https://rank.example.org", true},
		{"http://10.0.0.5/contests", true}, // IP-range blocking is at dial time
		{"file:///etc/passwd", false},
		{"gopher://x", false},
		{"http://", false},
	}
	for _, c := range cases {
		u, err := url.Parse(c.raw)
		if err != nil {
			t.Fatalf("parse %s: %v", c.raw, err)
		}
		err = CheckURL(u)
		got := err == nil
		if got != c.want {
			t.Errorf("CheckURL(%s) valid=%v, want %v (err=%v)", c.raw, got, c.want, err)
		}
	}
}
