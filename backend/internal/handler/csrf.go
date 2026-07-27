package handler

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// originCheck is defense-in-depth against CSRF on state-changing admin routes.
// SameSite=Lax already blocks cross-site POST/PATCH/DELETE; this additionally
// rejects requests whose Origin header names a different host. Same-origin
// requests (Origin absent, or Origin matching the request host) pass through,
// so legitimate SPA and API clients are unaffected.
func originCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			// Non-browser clients (curl, the bearer-token API) carry no Origin.
			// They authenticate via JWT; cookies are not accepted without a
			// browser issuing SameSite, so allowing them is safe.
			c.Next()
			return
		}
		u, err := url.Parse(origin)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid origin"})
			return
		}
		if !sameHost(u.Host, c.Request.Host) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "cross-origin not allowed"})
			return
		}
		c.Next()
	}
}

// sameHost compares two host[:port] strings on the host portion only.
func sameHost(a, b string) bool {
	return strings.ToLower(hostOnly(a)) == strings.ToLower(hostOnly(b))
}

func hostOnly(h string) string {
	if i := strings.LastIndex(h, ":"); i >= 0 && !strings.HasPrefix(h, "[") {
		// Keep the colon inside an IPv6 literal; otherwise strip the port.
		if strings.Count(h, ":") == 1 {
			return h[:i]
		}
	}
	return h
}
