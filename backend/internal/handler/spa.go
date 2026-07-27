package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// mountSPA serves the built Vue SPA from FrontendDist with history-mode fallback:
// unknown non-API, non-raw paths return index.html so client-side routing works.
func (s *Server) mountSPA(r *gin.Engine) {
	dist := s.cfg.FrontendDist
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api") || strings.HasPrefix(p, "/raw") {
			jsonErr(c, http.StatusNotFound, "not found")
			return
		}
		fp := filepath.Join(dist, filepath.Clean("/"+p))
		if info, err := os.Stat(fp); err == nil && !info.IsDir() {
			c.File(fp)
			return
		}
		idx := filepath.Join(dist, "index.html")
		if _, err := os.Stat(idx); err != nil {
			jsonErr(c, http.StatusNotFound, "frontend not built")
			return
		}
		c.File(idx)
	})
}