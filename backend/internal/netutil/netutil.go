// Package netutil provides an HTTP client that blocks outbound requests to
// private, loopback, link-local (cloud metadata) and other reserved addresses,
// mitigating server-side request forgery (SSRF) in the dump/fetch paths.
package netutil

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

// Options controls the safe client behaviour.
type Options struct {
	Timeout      time.Duration
	InsecureTLS  bool // skip TLS certificate verification (self-signed judges)
	AllowPrivate bool // permit RFC1918/ULA destinations (internal/LAN judges)
}

// NewClient returns an *http.Client whose dialer refuses to connect to
// blocked IP ranges and which re-validates every redirect target.
func NewClient(opts Options) *http.Client {
	dialer := &net.Dialer{
		Timeout: 30 * time.Second,
		Control: control(opts.AllowPrivate),
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if opts.InsecureTLS {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	c := &http.Client{
		Timeout:   opts.Timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			return CheckURL(req.URL)
		},
	}
	return c
}

// CheckURL validates that a URL uses an allowed scheme and has a host.
// IP-range blocking (private, loopback, link-local/metadata) is enforced at
// dial time by the Dialer.Control function, which knows the allowPrivate
// policy; CheckURL only rejects unsafe schemes and malformed hosts up front.
func CheckURL(u *url.URL) error {
	if u == nil {
		return fmt.Errorf("nil url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("scheme %q not allowed", u.Scheme)
	}
	if u.Hostname() == "" {
		return fmt.Errorf("missing host")
	}
	return nil
}

// control returns a Dialer.Control function that inspects the resolved address
// right before the socket is opened and aborts the connection if it falls in a
// blocked range.
func control(allowPrivate bool) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("non-IP dial target %q", address)
		}
		if isBlocked(ip, allowPrivate) {
			return fmt.Errorf("blocked reserved address %s", ip)
		}
		return nil
	}
}

// isBlocked reports whether an IP is in a range the dumpers must never reach.
// Link-local (169.254.0.0/16, incl. cloud metadata 169.254.169.254) is always
// blocked. Loopback, unspecified, private/ULA and multicast ranges are blocked
// unless allowPrivate is set (e.g. for internal/LAN judges or local tests).
func isBlocked(ip net.IP, allowPrivate bool) bool {
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if allowPrivate {
		return false
	}
	return ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		isPrivateV6(ip) || ip.IsInterfaceLocalMulticast() || ip.IsMulticast()
}

// isPrivateV6 covers ULA (fc00::/7) and the IPv4-mapped private ranges that
// net.IP.IsPrivate does not always handle for mapped forms.
func isPrivateV6(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		return false
	}
	if len(ip) == 16 && ip[0]&0xfe == 0xfc {
		return true
	}
	return false
}
