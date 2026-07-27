package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/store"
)

// scoreboardDTO is the public JSON shape for a scoreboard.
type scoreboardDTO struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Year        int    `json:"year"`
	Type        string `json:"type"`
	ExternalURL string `json:"external_url,omitempty"`
	Status      string `json:"status"`
}

func toDTO(s *store.Scoreboard) scoreboardDTO {
	return scoreboardDTO{
		ID: s.ID, Slug: s.Slug, Title: s.Title, Category: s.Category, Year: s.Year,
		Type: s.Type, ExternalURL: s.ExternalURL, Status: s.Status,
	}
}

// GET /api/scoreboards?category=&year=&type=
func (s *Server) listScoreboards(c *gin.Context) {
	f := store.ScoreboardFilter{
		Category: c.Query("category"),
		Type:     c.Query("type"),
		Status:   "published",
	}
	if y := c.Query("year"); y != "" {
		f.Year = atoiSafe(y)
	}
	list, err := store.ListScoreboards(c.Request.Context(), s.db, f)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]scoreboardDTO, 0, len(list))
	for _, sb := range list {
		out = append(out, toDTO(sb))
	}
	jsonOK(c, gin.H{"items": out})
}

// GET /api/scoreboards/:slug
func (s *Server) getScoreboard(c *gin.Context) {
	sb, err := store.GetScoreboardBySlug(c.Request.Context(), s.db, c.Param("slug"))
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	if sb.Status != "published" {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	jsonOK(c, toDTO(sb))
}

// GET /api/scoreboards/:slug/scoreboard-data  (DOMjudge aggregated standings)
func (s *Server) getScoreboardData(c *gin.Context) {
	sb, err := store.GetScoreboardBySlug(c.Request.Context(), s.db, c.Param("slug"))
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	if sb.Status != "published" {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	if sb.Type != "domjudge" {
		jsonErr(c, http.StatusBadRequest, "not a domjudge scoreboard")
		return
	}
	data, err := s.loadDOMjudgeBundle(sb)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, data)
}

func atoiSafe(v string) int {
	n := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}