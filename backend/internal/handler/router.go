package handler

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cmsrank/config"
	"cmsrank/internal/auth"
	"cmsrank/internal/crypto"
	"cmsrank/internal/scoreboard"
	"cmsrank/internal/worker"
)

// Server wires all dependencies and builds the Gin engine.
type Server struct {
	cfg    *config.Config
	db     *sql.DB
	auth   *auth.Service
	box    *crypto.Box
	sb     *scoreboard.Service
	worker *worker.Worker
}

// New creates a Server.
func New(cfg *config.Config, db *sql.DB, authn *auth.Service, box *crypto.Box, sb *scoreboard.Service, w *worker.Worker) *Server {
	return &Server{cfg: cfg, db: db, auth: authn, box: box, sb: sb, worker: w}
}

// Build returns the configured Gin engine.
func (s *Server) Build() *gin.Engine {
	if s.cfg.Dev {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(securityHeaders(s.cfg.Dev, s.cfg.BaseURL))
	r.Use(hostIsolation(s.cfg.RawHost()))
	r.Use(corsMiddleware(s.cfg.Dev))

	api := r.Group("/api")
	{
		api.GET("/scoreboards", s.listScoreboards)
		api.GET("/scoreboards/:slug", s.getScoreboard)
		api.GET("/scoreboards/:slug/scoreboard-data", s.getScoreboardData)
	}

	// SEO: dynamic sitemap listing every published scoreboard.
	r.GET("/sitemap.xml", s.sitemap)

	// CMS static file tree.
	s.sb.RegisterRaw(r.Group("/raw"))

	admin := api.Group("/admin")
	admin.Use(originCheck())
	admin.POST("/login", s.loginLimit(), s.adminLogin)
	admin.POST("/logout", s.adminLogout)

	adminAuth := admin.Group("")
	adminAuth.Use(s.auth.Require())
	{
		adminAuth.GET("/me", s.adminMe)
		adminAuth.GET("/scoreboards", s.adminListScoreboards)
		adminAuth.PATCH("/scoreboards/:id", s.adminUpdateScoreboard)
		adminAuth.DELETE("/scoreboards/:id", s.adminDeleteScoreboard)
		adminAuth.POST("/scoreboards/upload", s.adminUploadZip)

		adminAuth.GET("/sources", s.adminListSources)
		adminAuth.POST("/sources", s.adminCreateSource)
		adminAuth.PATCH("/sources/:id", s.adminUpdateSource)
		adminAuth.DELETE("/sources/:id", s.adminDeleteSource)
		adminAuth.POST("/sources/:id/fetch", s.adminFetchSource)

		adminAuth.GET("/jobs", s.adminListJobs)
		adminAuth.GET("/jobs/:id", s.adminGetJob)
	}

	// SPA (production). In dev the frontend is served by Vite.
	if !s.cfg.Dev {
		s.mountSPA(r)
	}
	return r
}

func corsMiddleware(dev bool) gin.HandlerFunc {
	allowed := map[string]bool{
		"http://localhost:5173": true,
		"http://127.0.0.1:5173": true,
	}
	return func(c *gin.Context) {
		if dev {
			origin := c.Request.Header.Get("Origin")
			if allowed[origin] {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			}
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}

// securityHeaders adds baseline browser defenses to every response. HSTS is
// only emitted for HTTPS requests (direct or via X-Forwarded-Proto) to avoid
// pinning HTTP in dev. /raw responses are framed by the SPA, so they get a
// CSP frame-ancestors allowing the main origin instead of X-Frame-Options DENY.
func securityHeaders(dev bool, baseURL string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(c.Request.URL.Path, "/raw") {
			// Allow the main SPA origin to embed archived CMS trees, and no one
			// else. Fall back to 'self' (dev, same-origin proxy).
			ancestors := "'self'"
			if baseURL != "" {
				ancestors = baseURL
			}
			h.Set("Content-Security-Policy", "frame-ancestors "+ancestors)
		} else {
			h.Set("X-Frame-Options", "DENY")
		}
		if !dev && (c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https") {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		c.Next()
	}
}

// hostIsolation enforces a split-origin deployment: when a raw subdomain is
// configured, uploaded CMS static trees (/raw) are served only on that
// subdomain, and every other path (admin API, SPA) is refused there. This
// prevents third-party JavaScript inside archived dumps from running in the same
// origin as the admin app and reaching its cookie-protected APIs. With no raw
// host configured (dev/self-hosted) it is a no-op.
func hostIsolation(rawHost string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if rawHost == "" {
			c.Next()
			return
		}
		// Prefer X-Forwarded-Host (set by cloudflared / reverse proxies) so the
		// check works even if the proxy rewrites the Host header.
		host := c.GetHeader("X-Forwarded-Host")
		if host == "" {
			host = c.Request.Host
		} else if i := strings.IndexByte(host, ','); i >= 0 {
			host = host[:i] // first hop only
		}
		host = strings.ToLower(hostOnly(host))
		isRaw := host == rawHost
		path := c.Request.URL.Path
		if isRaw {
			if !strings.HasPrefix(path, "/raw") {
				c.Status(http.StatusNotFound)
				c.Abort()
				return
			}
		} else {
			if strings.HasPrefix(path, "/raw") {
				c.Status(http.StatusNotFound)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}
