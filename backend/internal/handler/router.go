package handler

import (
	"database/sql"
	"net/http"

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
	admin.POST("/login", s.adminLogin)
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
	return func(c *gin.Context) {
		if dev {
			c.Header("Access-Control-Allow-Origin", c.Request.Header.Get("Origin"))
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}