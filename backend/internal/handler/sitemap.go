package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/store"
)

// baseURL returns the absolute base URL for sitemap entries. A configured
// BASE_URL is preferred (immune to Host header injection); otherwise the
// request scheme/host is used as a fallback for dev/self-hosted setups.
func (s *Server) baseURL(c *gin.Context) string {
	if s.cfg.BaseURL != "" {
		return s.cfg.BaseURL
	}
	scheme := c.GetHeader("X-Forwarded-Proto")
	if scheme == "" {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = c.Request.URL.Host
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

// GET /sitemap.xml — lists the homepage plus every published scoreboard so
// search engines can discover each /s/<slug> page even though the SPA renders
// client-side.
func (s *Server) sitemap(c *gin.Context) {
	base := strings.TrimRight(s.baseURL(c), "/")
	lastmod := time.Now().UTC().Format("2006-01-02")

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	b.WriteString(fmt.Sprintf("  <url><loc>%s/</loc><lastmod>%s</lastmod><changefreq>weekly</changefreq><priority>1.0</priority></url>\n", base, lastmod))

	list, err := store.ListScoreboards(c.Request.Context(), s.db, store.ScoreboardFilter{Status: "published"})
	if err == nil {
		for _, sb := range list {
			loc := fmt.Sprintf("%s/s/%s/", base, sb.Slug)
			b.WriteString(fmt.Sprintf("  <url><loc>%s</loc><changefreq>monthly</changefreq><priority>0.7</priority></url>\n", loc))
		}
	}
	b.WriteString(`</urlset>`)

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.String(http.StatusOK, b.String())
}
