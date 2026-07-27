package handler

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// loginLimiter throttles /api/admin/login attempts per peer IP + username to
// slow online password guessing. It is an in-process, best-effort guard; for a
// multi-instance deployment put a real rate limiter at the edge.
type loginLimiter struct {
	mu     sync.Mutex
	hits   map[string]*bucket
	window time.Duration
	max    int
}

type bucket struct {
	count    int
	firstHit time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{
		hits:   make(map[string]*bucket),
		window: 10 * time.Minute,
		max:    10, // 10 attempts per IP+username per window
	}
}

func (l *loginLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.hits[key]
	if !ok || now.Sub(b.firstHit) > l.window {
		l.hits[key] = &bucket{count: 1, firstHit: now}
		// Opportunistic GC of stale entries.
		if len(l.hits) > 4096 {
			for k, bb := range l.hits {
				if now.Sub(bb.firstHit) > l.window {
					delete(l.hits, k)
				}
			}
		}
		return true
	}
	b.count++
	return b.count <= l.max
}

func (s *Server) loginLimit() gin.HandlerFunc {
	lim := newLoginLimiter()
	return func(c *gin.Context) {
		// Bound per peer IP. Reading the username would consume the request
		// body before the handler can bind it, so we key on IP only. An
		// attacker from one IP cannot lock out a specific account — they
		// only exhaust their own attempt budget.
		if !lim.allow(clientIP(c)) {
			c.Header("Retry-After", "600")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many attempts, try again later"})
			return
		}
		c.Next()
	}
}

// clientIP returns the peer IP, preferring X-Forwarded-For when set (the app
// runs behind cloudflared / a reverse proxy).
func clientIP(c *gin.Context) string {
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	return c.ClientIP()
}
